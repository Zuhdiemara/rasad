package platform

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type failingAuditBackend struct{ *MemoryBackend }

func (f *failingAuditBackend) AppendTrace(context.Context, RouteDecision) error {
	return errors.New("database unavailable")
}

func TestAuditOutageFailsRouteClosed(t *testing.T) {
	store := NewStoreWithBackend(&failingAuditBackend{NewMemoryBackend()})
	decision := store.Route(RouteRequest{AgentID: "nizam", Capability: "chat"})
	if decision.Allowed || decision.Reason != "audit storage unavailable; failed closed" {
		t.Fatalf("unexpected decision: %#v", decision)
	}
}

func TestProviderOutageFailsClosed(t *testing.T) {
	store := NewStore()
	for index := range store.providers {
		store.providers[index].Healthy = false
	}
	if decision := store.Route(RouteRequest{AgentID: "nizam"}); decision.Allowed {
		t.Fatal("provider outage was ignored")
	}
}

func TestStaleEvaluationBlocksProduction(t *testing.T) {
	store := NewStore()
	store.evaluationAt["nizam"] = time.Now().Add(-31 * 24 * time.Hour)
	_, err := store.RequestDeployment(DeploymentRequest{AgentID: "nizam", Version: "3.0.0", Environment: "production", ChangeTicket: "CHG-STALE"}, "requester")
	if err == nil {
		t.Fatal("stale evaluation was accepted")
	}
}

func TestConcurrentApprovalHasOneWinner(t *testing.T) {
	store := NewStore()
	deployment, err := store.RequestDeployment(DeploymentRequest{AgentID: "nizam", Version: "3.0.0", Environment: "production", ChangeTicket: "CHG-RACE"}, "requester")
	if err != nil {
		t.Fatal(err)
	}
	var winners atomic.Int64
	var group sync.WaitGroup
	for index := 0; index < 20; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := store.ApproveDeployment(deployment.ID, newID("approver")); err == nil {
				winners.Add(1)
			}
		}()
	}
	group.Wait()
	if winners.Load() != 1 {
		t.Fatalf("got %d successful approvals", winners.Load())
	}
}

func TestExpiredSessionIsRejected(t *testing.T) {
	auth := NewAuth("01234567890123456789012345678901", false)
	session, _ := auth.sign(User{ID: "expired", Role: RoleAdmin}, time.Now().Add(-time.Minute))
	if _, ok := auth.verify(session); ok {
		t.Fatal("expired session accepted")
	}
}
