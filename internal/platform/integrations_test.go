package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNizamSearchAdapter(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/search" || r.URL.Query().Get("mode") != "rerank" {
			t.Fatalf("unexpected request: %s", r.URL.String())
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{map[string]any{"title": "Article 109"}}})
	}))
	defer upstream.Close()

	client := NewIntegrations(upstream.URL, upstream.URL)
	result, err := client.SearchNizam(context.Background(), NizamSearchRequest{Question: "annual leave", Law: "labor"})
	if err != nil {
		t.Fatal(err)
	}
	if result["source"] != "nizam-live" {
		t.Fatalf("unexpected result: %#v", result)
	}
}

func TestMiyarEvaluationCountsOnlyPasses(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		verdict := "pass"
		if body["case"] == "bad" {
			verdict = "fail"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"case": body["case"], "verdict": verdict, "by": "code", "ms": 12})
	}))
	defer upstream.Close()

	client := NewIntegrations(upstream.URL, upstream.URL)
	result, err := client.RunMiyar(context.Background(), MiyarRunRequest{AgentID: "nizam", Suite: "nizam", Cases: []string{"good", "bad"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Passed != 1 || result.Total != 2 || result.Score != .5 {
		t.Fatalf("unexpected evaluation: %#v", result)
	}
}
