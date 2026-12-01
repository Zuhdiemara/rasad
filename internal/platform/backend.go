package platform

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Backend holds the evidence Rasad must not lose: route decisions, evaluations,
// and deployment decisions. The agent catalog remains configuration.
type Backend interface {
	AppendTrace(context.Context, RouteDecision) error
	Traces(context.Context, int) ([]RouteDecision, error)
	AppendDeployment(context.Context, Deployment) error
	UpdateDeployment(context.Context, Deployment) error
	Deployments(context.Context, int) ([]Deployment, error)
	AppendEvaluation(context.Context, Evaluation) error
	Evaluations(context.Context, int) ([]Evaluation, error)
	Ping(context.Context) error
	VerifyAudit(context.Context) (AuditVerification, error)
	Close()
}

type MemoryBackend struct {
	mu          sync.RWMutex
	traces      []RouteDecision
	deployments []Deployment
	evaluations []Evaluation
	audit       []AuditRecord
}

func NewMemoryBackend() *MemoryBackend { return &MemoryBackend{} }

func (m *MemoryBackend) AppendTrace(_ context.Context, item RouteDecision) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.traces = prependLimit(item, m.traces, 100)
	m.appendAudit("route.decision", item.TraceID, item, item.CreatedAt)
	return nil
}

func (m *MemoryBackend) Traces(_ context.Context, limit int) ([]RouteDecision, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return copyLimit(m.traces, limit), nil
}

func (m *MemoryBackend) AppendDeployment(_ context.Context, item Deployment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deployments = prependLimit(item, m.deployments, 100)
	m.appendAudit("deployment.requested", item.ID, item, item.CreatedAt)
	return nil
}

func (m *MemoryBackend) UpdateDeployment(_ context.Context, item Deployment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for index := range m.deployments {
		if m.deployments[index].ID == item.ID {
			m.deployments[index] = item
			m.appendAudit("deployment.approved", item.ID, item, *item.ApprovedAt)
			return nil
		}
	}
	return errors.New("deployment not found")
}

func (m *MemoryBackend) Deployments(_ context.Context, limit int) ([]Deployment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return copyLimit(m.deployments, limit), nil
}

func (m *MemoryBackend) AppendEvaluation(_ context.Context, item Evaluation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.evaluations = prependLimit(item, m.evaluations, 100)
	m.appendAudit("evaluation.completed", item.ID, item, item.CreatedAt)
	return nil
}

func (m *MemoryBackend) Evaluations(_ context.Context, limit int) ([]Evaluation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return copyLimit(m.evaluations, limit), nil
}

func (m *MemoryBackend) Ping(context.Context) error { return nil }
func (m *MemoryBackend) Close()                     {}

func (m *MemoryBackend) VerifyAudit(context.Context) (AuditVerification, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return verifyAuditRecords(append([]AuditRecord(nil), m.audit...)), nil
}

func (m *MemoryBackend) appendAudit(kind, id string, value any, createdAt time.Time) {
	previous := ""
	if len(m.audit) > 0 {
		previous = m.audit[len(m.audit)-1].Hash
	}
	m.audit = append(m.audit, newAuditRecord(int64(len(m.audit)+1), previous, kind, id, value, createdAt))
}

func prependLimit[T any](item T, items []T, limit int) []T {
	items = append([]T{item}, items...)
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func copyLimit[T any](items []T, limit int) []T {
	if len(items) == 0 {
		return []T{}
	}
	if limit <= 0 || limit > len(items) {
		limit = len(items)
	}
	return append([]T(nil), items[:limit]...)
}
