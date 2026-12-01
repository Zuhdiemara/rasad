package platform

import "testing"

func TestRestrictedTrafficStaysInSaudi(t *testing.T) {
	store := NewStore()
	decision := store.Route(RouteRequest{AgentID: "cleanpass", Capability: "chat"})
	if !decision.Allowed {
		t.Fatalf("expected route, got %s", decision.Reason)
	}
	if decision.Region != "sa-riyadh" {
		t.Fatalf("restricted data routed to %s", decision.Region)
	}
}

func TestBudgetCanFailClosed(t *testing.T) {
	decision := NewStore().Route(RouteRequest{AgentID: "cleanpass", MaxCostSAR: 1})
	if decision.Allowed {
		t.Fatal("expected route to fail closed")
	}
}

func TestClassificationCannotBeDowngraded(t *testing.T) {
	decision := NewStore().Route(RouteRequest{AgentID: "cleanpass", Classification: Public})
	if !decision.Allowed || decision.Region != "sa-riyadh" {
		t.Fatal("request downgraded the catalog policy")
	}
}

func TestEvaluationGateBlocksDeployment(t *testing.T) {
	_, err := NewStore().Deploy(DeploymentRequest{AgentID: "wakeel", Version: "1.5.0", Environment: "production", ChangeTicket: "CHG-42"})
	if err == nil {
		t.Fatal("expected failed evaluation gate")
	}
}

func TestProductionNeedsChangeTicket(t *testing.T) {
	_, err := NewStore().Deploy(DeploymentRequest{AgentID: "nizam", Version: "1.9.0", Environment: "production"})
	if err == nil {
		t.Fatal("expected change-ticket requirement")
	}
}

func TestPassingDeployment(t *testing.T) {
	deployment, err := NewStore().Deploy(DeploymentRequest{AgentID: "nizam", Version: "1.9.0", Environment: "production", ChangeTicket: "CHG-43"})
	if err != nil || deployment.Gate != "passed" {
		t.Fatalf("unexpected deployment: %#v %v", deployment, err)
	}
}

func TestEvaluationScoreRestoresAfterRestart(t *testing.T) {
	backend := NewMemoryBackend()
	first := NewStoreWithBackend(backend)
	if err := first.ApplyEvaluation(Evaluation{ID: "eval_restart", AgentID: "nizam", Suite: "nizam", Source: "miyar-live", Passed: 4, Total: 5}); err != nil {
		t.Fatal(err)
	}
	second := NewStoreWithBackend(backend)
	var score float64
	for _, agent := range second.Agents() {
		if agent.ID == "nizam" {
			score = agent.EvalScore
		}
	}
	if score != .8 {
		t.Fatalf("got restored score %.2f", score)
	}
	if _, err := second.Deploy(DeploymentRequest{AgentID: "nizam", Version: "2.0.0", Environment: "production", ChangeTicket: "CHG-99"}); err == nil {
		t.Fatal("restored failing score did not block deployment")
	}
}

func TestProductionNeedsDifferentApprover(t *testing.T) {
	store := NewStore()
	deployment, err := store.RequestDeployment(DeploymentRequest{AgentID: "nizam", Version: "2.0.0", Environment: "production", ChangeTicket: "CHG-100"}, "requester")
	if err != nil {
		t.Fatal(err)
	}
	if deployment.Status != "pending_approval" {
		t.Fatalf("got %s", deployment.Status)
	}
	if _, err := store.ApproveDeployment(deployment.ID, "requester"); err == nil {
		t.Fatal("self-approval was allowed")
	}
	approved, err := store.ApproveDeployment(deployment.ID, "different-manager")
	if err != nil || approved.Status != "approved" {
		t.Fatalf("approval failed: %#v %v", approved, err)
	}
}
