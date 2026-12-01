package platform

import (
	"encoding/json"
	"time"
)

type Classification string

const (
	Public       Classification = "public"
	Internal     Classification = "internal"
	Confidential Classification = "confidential"
	Restricted   Classification = "restricted"
)

type Agent struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	NameAR           string         `json:"name_ar"`
	Owner            string         `json:"owner"`
	Domain           string         `json:"domain"`
	Version          string         `json:"version"`
	Environment      string         `json:"environment"`
	Status           string         `json:"status"`
	Classification   Classification `json:"classification"`
	Residency        string         `json:"residency"`
	ApprovalRequired bool           `json:"approval_required"`
	EvalScore        float64        `json:"eval_score"`
	EvalThreshold    float64        `json:"eval_threshold"`
	P95MS            int            `json:"p95_ms"`
	CostSARPer1K     float64        `json:"cost_sar_per_1k"`
	Requests24H      int            `json:"requests_24h"`
	ErrorRate        float64        `json:"error_rate"`
}

type Provider struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Region       string          `json:"region"`
	MaxClass     Classification  `json:"max_classification"`
	CostSAR      float64         `json:"cost_sar_per_1k"`
	P95MS        int             `json:"p95_ms"`
	Healthy      bool            `json:"healthy"`
	Capabilities map[string]bool `json:"-"`
}

type RouteRequest struct {
	AgentID        string         `json:"agent_id"`
	Classification Classification `json:"classification"`
	RequireSaudi   bool           `json:"require_saudi"`
	MaxCostSAR     float64        `json:"max_cost_sar_per_1k"`
	Capability     string         `json:"capability"`
}

type RouteDecision struct {
	TraceID      string    `json:"trace_id"`
	AgentID      string    `json:"agent_id"`
	ProviderID   string    `json:"provider_id,omitempty"`
	ProviderName string    `json:"provider_name,omitempty"`
	Region       string    `json:"region,omitempty"`
	Allowed      bool      `json:"allowed"`
	Reason       string    `json:"reason"`
	CostSAR      float64   `json:"cost_sar_per_1k,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type DeploymentRequest struct {
	AgentID      string `json:"agent_id"`
	Version      string `json:"version"`
	Environment  string `json:"environment"`
	ChangeTicket string `json:"change_ticket"`
}

type Deployment struct {
	ID           string     `json:"id"`
	AgentID      string     `json:"agent_id"`
	Version      string     `json:"version"`
	Environment  string     `json:"environment"`
	ChangeTicket string     `json:"change_ticket"`
	Status       string     `json:"status"`
	Gate         string     `json:"gate"`
	RequestedBy  string     `json:"requested_by"`
	ApprovedBy   string     `json:"approved_by,omitempty"`
	ApprovedAt   *time.Time `json:"approved_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

type Evaluation struct {
	ID        string           `json:"id"`
	AgentID   string           `json:"agent_id"`
	Suite     string           `json:"suite"`
	Source    string           `json:"source"`
	Passed    int              `json:"passed"`
	Total     int              `json:"total"`
	Score     float64          `json:"score"`
	Threshold float64          `json:"threshold"`
	Gate      string           `json:"gate"`
	Cases     []EvaluationCase `json:"cases"`
	CreatedAt time.Time        `json:"created_at"`
}

type EvaluationCase struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	By      string `json:"by,omitempty"`
	MS      int    `json:"ms,omitempty"`
}

type MiyarRunRequest struct {
	AgentID string   `json:"agent_id"`
	Suite   string   `json:"suite"`
	Cases   []string `json:"cases"`
	Judge   bool     `json:"judge"`
}

type NizamSearchRequest struct {
	Question string `json:"question"`
	Law      string `json:"law,omitempty"`
}

type Overview struct {
	Agents           int     `json:"agents"`
	HealthyAgents    int     `json:"healthy_agents"`
	Requests24H      int     `json:"requests_24h"`
	EstimatedCostSAR float64 `json:"estimated_cost_sar_24h"`
	OpenIncidents    int     `json:"open_incidents"`
	EvalGatesPassed  int     `json:"eval_gates_passed"`
}

type AuditRecord struct {
	Sequence  int64           `json:"sequence"`
	Kind      string          `json:"kind"`
	RecordID  string          `json:"record_id"`
	Payload   json.RawMessage `json:"payload"`
	Previous  string          `json:"previous_hash"`
	Hash      string          `json:"record_hash"`
	CreatedAt time.Time       `json:"created_at"`
}

type AuditVerification struct {
	Valid      bool   `json:"valid"`
	Records    int    `json:"records"`
	BrokenAt   int64  `json:"broken_at,omitempty"`
	LatestHash string `json:"latest_hash,omitempty"`
}
