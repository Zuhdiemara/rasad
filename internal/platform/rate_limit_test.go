package platform

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMutationRateLimit(t *testing.T) {
	limiter := NewRateLimiter(2, time.Minute)
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	for attempt := 0; attempt < 3; attempt++ {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/routes", nil)
		request.RemoteAddr = "192.0.2.1:1234"
		handler.ServeHTTP(recorder, request)
		if attempt < 2 && recorder.Code != 204 {
			t.Fatalf("attempt %d got %d", attempt, recorder.Code)
		}
		if attempt == 2 && recorder.Code != 429 {
			t.Fatalf("limit got %d", recorder.Code)
		}
	}
}
