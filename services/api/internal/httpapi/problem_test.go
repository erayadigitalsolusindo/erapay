package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteErrorProblemJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, httptest.NewRequest("POST", "/v1/payments", nil), http.StatusTooManyRequests, "RATE_LIMITED", "slow down", true)

	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json; charset=utf-8" {
		t.Fatalf("content-type = %q", ct)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 must carry Retry-After")
	}
	var b problem
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if b.Status != 429 || b.Title != "Too Many Requests" || b.Detail != "slow down" || b.Instance != "/v1/payments" ||
		b.Type != "urn:erapay:error:RATE_LIMITED" || b.Code != "RATE_LIMITED" || !b.Retryable {
		t.Fatalf("problem = %+v", b)
	}
	// Old shape must keep working for existing clients.
	if b.Error.Code != "RATE_LIMITED" || b.Error.Message != "slow down" || !b.Error.Retryable {
		t.Fatalf("legacy error = %+v", b.Error)
	}
}
