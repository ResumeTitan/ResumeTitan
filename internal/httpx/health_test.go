package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"resumetitan/internal/httpx"
	"testing"
)

func TestGetHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	httpx.GetHealth(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if got, want := rec.Body.String(), `{"ok":true}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}
