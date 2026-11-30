package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"resumetitan/internal/httpx"
	"strings"
	"testing"
)

// TestErrorBodiesNeverLeakInternals drives several real error paths and asserts
// none of the response bodies contains a Go error string or a stack trace.
func TestErrorBodiesNeverLeakInternals(t *testing.T) {
	panicHandler := httpx.RecoveryMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("super-secret-panic-value")
	}))
	oversized := httpx.MaxBodySizeMiddleware(10)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name    string
		handler http.Handler
		req     *http.Request
	}{
		{
			name:    "panic recovery",
			handler: panicHandler,
			req:     httptest.NewRequest(http.MethodGet, "/panic", nil),
		},
		{
			name:    "api not found",
			handler: http.HandlerFunc(httpx.NotFoundHandler),
			req:     httptest.NewRequest(http.MethodGet, "/api/missing", nil),
		},
		{
			name:    "oversized body",
			handler: oversized,
			req:     httptest.NewRequest(http.MethodPost, "/api/thing", strings.NewReader(strings.Repeat("a", 100))),
		},
	}

	banned := []string{"goroutine", "runtime.", "panic:", ".go:", "super-secret-panic-value"}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tt.handler.ServeHTTP(rec, tt.req)

			body := rec.Body.String()
			for _, b := range banned {
				if strings.Contains(body, b) {
					t.Errorf("error body leaks %q: %s", b, body)
				}
			}
		})
	}
}
