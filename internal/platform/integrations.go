package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
)

type Integrations struct {
	NizamURL string
	MiyarURL string
	client   *http.Client
}

func NewIntegrations(nizamURL, miyarURL string) *Integrations {
	return &Integrations{
		NizamURL: strings.TrimRight(nizamURL, "/"),
		MiyarURL: strings.TrimRight(miyarURL, "/"),
		client:   &http.Client{Timeout: 25 * time.Second},
	}
}

func (i *Integrations) Status(ctx context.Context) map[string]any {
	return map[string]any{
		"nizam": i.health(ctx, i.NizamURL+"/api/health"),
		"miyar": i.health(ctx, i.MiyarURL+"/api/status"),
	}
}

func (i *Integrations) health(ctx context.Context, endpoint string) map[string]any {
	started := time.Now()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	response, err := i.client.Do(req)
	if err != nil {
		return map[string]any{"healthy": false, "error": shortError(err)}
	}
	defer response.Body.Close()
	return map[string]any{"healthy": response.StatusCode == http.StatusOK, "status": response.StatusCode, "ms": time.Since(started).Milliseconds()}
}

func (i *Integrations) SearchNizam(ctx context.Context, input NizamSearchRequest) (map[string]any, error) {
	ctx, span := otel.Tracer("rasad/integrations").Start(ctx, "nizam.search")
	defer span.End()
	question := strings.TrimSpace(input.Question)
	if len([]rune(question)) < 3 {
		return nil, errors.New("question must be at least 3 characters")
	}
	params := url.Values{"q": {question}, "mode": {"rerank"}, "k": {"5"}}
	if input.Law != "" {
		params.Set("law", input.Law)
	}
	started := time.Now()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, i.NizamURL+"/api/search?"+params.Encode(), nil)
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))
	response, err := i.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("nizam unavailable: %w", err)
	}
	defer response.Body.Close()
	var payload map[string]any
	if err := decodeResponse(response, &payload); err != nil {
		return nil, err
	}
	payload["adapter_ms"] = time.Since(started).Milliseconds()
	payload["source"] = "nizam-live"
	span.SetAttributes(attribute.String("rasad.agent.id", "nizam"), attribute.Int64("rasad.upstream.ms", time.Since(started).Milliseconds()))
	return payload, nil
}

func (i *Integrations) RunMiyar(ctx context.Context, input MiyarRunRequest) (Evaluation, error) {
	ctx, span := otel.Tracer("rasad/integrations").Start(ctx, "miyar.evaluate")
	defer span.End()
	span.SetAttributes(attribute.String("rasad.agent.id", input.AgentID), attribute.String("rasad.evaluation.suite", input.Suite), attribute.Int("rasad.evaluation.cases", len(input.Cases)))
	if input.AgentID == "" || input.Suite == "" {
		return Evaluation{}, errors.New("agent_id and suite are required")
	}
	if len(input.Cases) == 0 || len(input.Cases) > 10 {
		return Evaluation{}, errors.New("provide 1 to 10 case IDs")
	}
	evaluation := Evaluation{
		ID: newID("eval"), AgentID: input.AgentID,
		Suite: input.Suite, Source: "miyar-live", Total: len(input.Cases), CreatedAt: time.Now().UTC(),
	}
	for _, caseID := range input.Cases {
		body := map[string]any{"suite": input.Suite, "case": caseID, "target": "agent:" + input.AgentID, "judge": input.Judge}
		encoded, _ := json.Marshal(body)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, i.MiyarURL+"/api/run", bytes.NewReader(encoded))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Rasad/0.2 evaluation-gate")
		otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))
		response, err := i.client.Do(req)
		if err != nil {
			return Evaluation{}, fmt.Errorf("miyar unavailable: %w", err)
		}
		var result struct {
			Case    string `json:"case"`
			Verdict string `json:"verdict"`
			By      string `json:"by"`
			MS      int    `json:"ms"`
		}
		err = decodeResponse(response, &result)
		response.Body.Close()
		if err != nil {
			return Evaluation{}, fmt.Errorf("miyar case %s: %w", caseID, err)
		}
		if result.Verdict == "pass" {
			evaluation.Passed++
		}
		evaluation.Cases = append(evaluation.Cases, EvaluationCase{ID: caseID, Verdict: result.Verdict, By: result.By, MS: result.MS})
	}
	evaluation.Score = float64(evaluation.Passed) / float64(evaluation.Total)
	span.SetAttributes(attribute.Int("rasad.evaluation.passed", evaluation.Passed), attribute.Float64("rasad.evaluation.score", evaluation.Score))
	return evaluation, nil
}

func decodeResponse(response *http.Response, target any) error {
	data, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var problem map[string]any
		_ = json.Unmarshal(data, &problem)
		return fmt.Errorf("upstream HTTP %d: %v", response.StatusCode, problem["error"])
	}
	if err := json.Unmarshal(data, target); err != nil {
		return errors.New("upstream returned invalid JSON")
	}
	return nil
}

func shortError(err error) string {
	message := err.Error()
	if len(message) > 160 {
		return message[:160]
	}
	return message
}
