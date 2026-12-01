package platform

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

type Store struct {
	mu           sync.RWMutex
	agents       map[string]Agent
	providers    []Provider
	backend      Backend
	evaluationAt map[string]time.Time
}

func NewStore() *Store {
	return NewStoreWithBackend(NewMemoryBackend())
}

func NewStoreWithBackend(backend Backend) *Store {
	store := &Store{
		agents: map[string]Agent{
			"cleanpass": {ID: "cleanpass", Name: "Cleanpass", NameAR: "كلين باس", Owner: "Revenue Cycle", Domain: "Healthcare", Version: "2.4.1", Environment: "production", Status: "healthy", Classification: Restricted, Residency: "saudi-only", ApprovalRequired: true, EvalScore: 0.988, EvalThreshold: 0.970, P95MS: 840, CostSARPer1K: 7.40, Requests24H: 18420, ErrorRate: 0.002},
			"nizam":     {ID: "nizam", Name: "Nizam", NameAR: "نظام", Owner: "Legal AI", Domain: "Government", Version: "1.8.0", Environment: "production", Status: "healthy", Classification: Public, Residency: "any", EvalScore: 0.950, EvalThreshold: 0.900, P95MS: 610, CostSARPer1K: 3.10, Requests24H: 9260, ErrorRate: 0.004},
			"mawid":     {ID: "mawid", Name: "Mawid", NameAR: "موعد", Owner: "Patient Access", Domain: "Healthcare", Version: "2.2.0", Environment: "production", Status: "degraded", Classification: Confidential, Residency: "saudi-preferred", ApprovalRequired: true, EvalScore: 0.926, EvalThreshold: 0.920, P95MS: 1280, CostSARPer1K: 4.80, Requests24H: 7105, ErrorRate: 0.019},
			"rafeeq":    {ID: "rafeeq", Name: "Rafeeq", NameAR: "رفيق", Owner: "Customer Experience", Domain: "Enterprise", Version: "3.2.0", Environment: "production", Status: "healthy", Classification: Internal, Residency: "saudi-preferred", EvalScore: 0.976, EvalThreshold: 0.950, P95MS: 540, CostSARPer1K: 2.90, Requests24H: 31480, ErrorRate: 0.003},
			"wakeel":    {ID: "wakeel", Name: "Wakeel", NameAR: "وكيل", Owner: "Disputes", Domain: "Financial Services", Version: "1.4.3", Environment: "staging", Status: "healthy", Classification: Restricted, Residency: "saudi-only", ApprovalRequired: true, EvalScore: 0.943, EvalThreshold: 0.950, P95MS: 930, CostSARPer1K: 6.20, Requests24H: 1830, ErrorRate: 0.006},
		},
		providers: []Provider{
			{ID: "allam-sa", Name: "ALLaM — Riyadh", Region: "sa-riyadh", MaxClass: Restricted, CostSAR: 5.90, P95MS: 760, Healthy: true, Capabilities: map[string]bool{"chat": true, "arabic": true}},
			{ID: "local-qwen", Name: "Qwen — Private cluster", Region: "sa-riyadh", MaxClass: Restricted, CostSAR: 8.20, P95MS: 980, Healthy: true, Capabilities: map[string]bool{"chat": true, "arabic": true, "vision": true}},
			{ID: "workers-ai", Name: "Workers AI", Region: "global", MaxClass: Internal, CostSAR: 2.40, P95MS: 510, Healthy: true, Capabilities: map[string]bool{"chat": true, "arabic": true}},
			{ID: "groq", Name: "Groq", Region: "global", MaxClass: Public, CostSAR: 1.70, P95MS: 290, Healthy: true, Capabilities: map[string]bool{"chat": true, "arabic": true}},
		},
		backend:      backend,
		evaluationAt: map[string]time.Time{},
	}
	for id := range store.agents {
		store.evaluationAt[id] = time.Now().UTC()
	}
	store.restoreEvaluationScores()
	return store
}

func (s *Store) restoreEvaluationScores() {
	items, err := s.backend.Evaluations(context.Background(), 100)
	if err != nil {
		return
	}
	seen := make(map[string]bool)
	for _, evaluation := range items {
		if seen[evaluation.AgentID] {
			continue
		}
		agent, ok := s.agents[evaluation.AgentID]
		if !ok {
			continue
		}
		agent.EvalScore = evaluation.Score
		s.agents[evaluation.AgentID] = agent
		s.evaluationAt[evaluation.AgentID] = evaluation.CreatedAt
		seen[evaluation.AgentID] = true
	}
}

func (s *Store) Agents() []Agent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Agent, 0, len(s.agents))
	for _, agent := range s.agents {
		items = append(items, agent)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items
}

func (s *Store) Overview() Overview {
	agents := s.Agents()
	var result Overview
	result.Agents = len(agents)
	for _, agent := range agents {
		if agent.Status == "healthy" {
			result.HealthyAgents++
		}
		result.Requests24H += agent.Requests24H
		result.EstimatedCostSAR += float64(agent.Requests24H) / 1000 * agent.CostSARPer1K
		if agent.EvalScore >= agent.EvalThreshold {
			result.EvalGatesPassed++
		}
	}
	result.EstimatedCostSAR = float64(int(result.EstimatedCostSAR*100)) / 100
	result.OpenIncidents = result.Agents - result.HealthyAgents
	return result
}

func (s *Store) Route(req RouteRequest) RouteDecision {
	s.mu.Lock()
	defer s.mu.Unlock()
	decision := RouteDecision{TraceID: newID("tr"), AgentID: req.AgentID, CreatedAt: time.Now().UTC()}
	agent, ok := s.agents[req.AgentID]
	if !ok {
		decision.Reason = "unknown agent"
		return s.saveTrace(decision)
	}
	classification := req.Classification
	if classification == "" {
		classification = agent.Classification
	}
	if rank(classification) < rank(agent.Classification) {
		classification = agent.Classification
	}
	requireSaudi := req.RequireSaudi || agent.Residency == "saudi-only"

	var candidates []Provider
	for _, provider := range s.providers {
		if !provider.Healthy || rank(provider.MaxClass) < rank(classification) {
			continue
		}
		if requireSaudi && provider.Region != "sa-riyadh" {
			continue
		}
		if req.MaxCostSAR > 0 && provider.CostSAR > req.MaxCostSAR {
			continue
		}
		if req.Capability != "" && !provider.Capabilities[req.Capability] {
			continue
		}
		candidates = append(candidates, provider)
	}
	if len(candidates) == 0 {
		decision.Reason = "no healthy provider satisfies classification, residency, capability and budget policy"
		return s.saveTrace(decision)
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].CostSAR == candidates[j].CostSAR {
			return candidates[i].P95MS < candidates[j].P95MS
		}
		return candidates[i].CostSAR < candidates[j].CostSAR
	})
	chosen := candidates[0]
	decision.ProviderID, decision.ProviderName, decision.Region = chosen.ID, chosen.Name, chosen.Region
	decision.CostSAR, decision.Allowed = chosen.CostSAR, true
	decision.Reason = "lowest-cost healthy route satisfying policy"
	return s.saveTrace(decision)
}

func (s *Store) saveTrace(decision RouteDecision) RouteDecision {
	if err := s.backend.AppendTrace(context.Background(), decision); err != nil {
		decision.Allowed = false
		decision.ProviderID, decision.ProviderName, decision.Region, decision.CostSAR = "", "", "", 0
		decision.Reason = "audit storage unavailable; failed closed"
	}
	return decision
}

func (s *Store) Traces() []RouteDecision {
	items, err := s.backend.Traces(context.Background(), 100)
	if err != nil {
		return []RouteDecision{}
	}
	return items
}

func (s *Store) Deploy(req DeploymentRequest) (Deployment, error) {
	return s.RequestDeployment(req, "system")
}

func (s *Store) RequestDeployment(req DeploymentRequest, requestedBy string) (Deployment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	agent, ok := s.agents[req.AgentID]
	if !ok {
		return Deployment{}, errors.New("unknown agent")
	}
	if req.Version == "" || req.Environment == "" {
		return Deployment{}, errors.New("version and environment are required")
	}
	if req.Environment == "production" && req.ChangeTicket == "" {
		return Deployment{}, errors.New("production requires a change ticket")
	}
	if agent.EvalScore < agent.EvalThreshold {
		return Deployment{}, fmt.Errorf("evaluation gate failed: %.1f%% is below %.1f%%", agent.EvalScore*100, agent.EvalThreshold*100)
	}
	if evaluatedAt := s.evaluationAt[req.AgentID]; req.Environment == "production" && (evaluatedAt.IsZero() || time.Since(evaluatedAt) > 30*24*time.Hour) {
		return Deployment{}, errors.New("evaluation evidence is stale; run Miyar before production")
	}
	status := "ready"
	if req.Environment == "production" {
		status = "pending_approval"
	}
	deployment := Deployment{ID: newID("dep"), AgentID: req.AgentID, Version: req.Version, Environment: req.Environment, ChangeTicket: req.ChangeTicket, Status: status, Gate: "passed", RequestedBy: requestedBy, CreatedAt: time.Now().UTC()}
	if err := s.backend.AppendDeployment(context.Background(), deployment); err != nil {
		return Deployment{}, errors.New("audit storage unavailable; deployment blocked")
	}
	return deployment, nil
}

func (s *Store) Deployments() []Deployment {
	items, err := s.backend.Deployments(context.Background(), 100)
	if err != nil {
		return []Deployment{}
	}
	return items
}

func (s *Store) ApproveDeployment(id, approvedBy string) (Deployment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.backend.Deployments(context.Background(), 100)
	if err != nil {
		return Deployment{}, errors.New("deployment storage unavailable")
	}
	for _, item := range items {
		if item.ID != id {
			continue
		}
		if item.Status != "pending_approval" {
			return Deployment{}, errors.New("deployment is not awaiting approval")
		}
		if item.RequestedBy == approvedBy {
			return Deployment{}, errors.New("requester cannot approve their own production deployment")
		}
		now := time.Now().UTC()
		item.Status, item.ApprovedBy, item.ApprovedAt = "approved", approvedBy, &now
		if err := s.backend.UpdateDeployment(context.Background(), item); err != nil {
			return Deployment{}, errors.New("approval could not be stored")
		}
		return item, nil
	}
	return Deployment{}, errors.New("deployment not found")
}

func (s *Store) ApplyEvaluation(evaluation Evaluation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	agent, ok := s.agents[evaluation.AgentID]
	if !ok {
		return errors.New("unknown agent")
	}
	if evaluation.Total <= 0 || evaluation.Passed < 0 || evaluation.Passed > evaluation.Total {
		return errors.New("invalid evaluation totals")
	}
	evaluation.Score = float64(evaluation.Passed) / float64(evaluation.Total)
	evaluation.Threshold = agent.EvalThreshold
	if evaluation.Score >= evaluation.Threshold {
		evaluation.Gate = "passed"
	} else {
		evaluation.Gate = "failed"
	}
	if err := s.backend.AppendEvaluation(context.Background(), evaluation); err != nil {
		return errors.New("evaluation storage unavailable")
	}
	agent.EvalScore = evaluation.Score
	s.agents[evaluation.AgentID] = agent
	s.evaluationAt[evaluation.AgentID] = evaluation.CreatedAt
	return nil
}

func (s *Store) Evaluations() []Evaluation {
	items, err := s.backend.Evaluations(context.Background(), 100)
	if err != nil {
		return []Evaluation{}
	}
	return items
}

func (s *Store) StorageReady(ctx context.Context) bool { return s.backend.Ping(ctx) == nil }
func (s *Store) VerifyAudit(ctx context.Context) (AuditVerification, error) {
	return s.backend.VerifyAudit(ctx)
}
func (s *Store) Close() { s.backend.Close() }

func rank(c Classification) int {
	switch c {
	case Public:
		return 0
	case Internal:
		return 1
	case Confidential:
		return 2
	case Restricted:
		return 3
	}
	return 3
}

func newID(prefix string) string {
	var value [12]byte
	if _, err := rand.Read(value[:]); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UTC().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(value[:])
}
