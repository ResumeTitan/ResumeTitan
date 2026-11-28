package httpx_test

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"resumetitan/internal/httpx"
	"testing"
)

type SecurityHeadersTest struct {
	name         string
	setupRequest func(*http.Request)
	expectHSTS   bool
}

func TestSecurityHeadersMiddleware(t *testing.T) {
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := httpx.SecurityHeadersMiddleware(nextHandler)

	tests := []SecurityHeadersTest{
		{
			name:         "plain HTTP request omits HSTS",
			setupRequest: func(r *http.Request) {},
			expectHSTS:   false,
		},
		{
			name: "direct TLS connection includes HSTS",
			setupRequest: func(r *http.Request) {
				// Simulated TLS
				r.TLS = &tls.ConnectionState{}
			},
			expectHSTS: true,
		},
		{
			name: "reverse proxy HTTPS handler include HSTS",
			setupRequest: func(r *http.Request) {
				r.Header.Set("X-Forwarded-Proto", "https")
			},
			expectHSTS: true,
		},
	}

	expectedHeaders := map[string]string{
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
		"Referrer-Policy":         "strict-origin-when-cross-origin",
		"Permissions-Policy":      "geolocation=(), microphone=(), camera=()",
		"Content-Security-Policy": "default-src 'self'; frame-ancestors 'none'",
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			tt.setupRequest(req)

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d", rec.Code)
			}

			// Verify standard security headers
			for header, want := range expectedHeaders {
				if got := rec.Header().Get(header); got != want {
					t.Errorf("header %s = %q, want %q", header, got, want)
				}
			}

			// Verify HSTS behavior
			gotHSTS := rec.Header().Get("Strict-Transport-Security")
			wantHSTS := "max-age=63072000; includeSubDomains; preload"

			if tt.expectHSTS && gotHSTS != wantHSTS {
				t.Errorf("Strict-Transport-Security = %q, want %q", gotHSTS, wantHSTS)
			}
			if !tt.expectHSTS && gotHSTS != "" {
				t.Errorf("expected no Strict-Transport-Security header, got %q", gotHSTS)
			}
		})
	}
}
