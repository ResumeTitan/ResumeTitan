package httpx_test

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"regexp"
	"resumetitan/internal/httpx"
	"testing"
)

type RequestIdTest struct {
	name            string
	inputId         string // inbound X-Request-ID value ("" = not sent)
	wantId          string // exact expected id ("" when a fresh one is generated)
	wantGenerated   bool   // expect a newly generated, well-formed id
	wantDistinctIds bool   // send two requests and require different ids
}

func TestRequestIdMiddleware(t *testing.T) {
	generatedIdPattern := regexp.MustCompile(`^[0-9a-f]{32}$`)

	tests := []RequestIdTest{
		{
			name:    "client sent id",
			inputId: "1234",
			wantId:  "1234",
		},
		{
			name:          "no id sent so id generated",
			inputId:       "",
			wantGenerated: true,
		},
		{
			name:            "two generated ids generate different values",
			inputId:         "",
			wantGenerated:   true,
			wantDistinctIds: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The distinct-ids case needs two requests; every other case needs one.
			requestCount := 1
			if tt.wantDistinctIds {
				requestCount = 2
			}

			var gotIds []string
			for i := 0; i < requestCount; i++ {
				var gotContextId string
				nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					gotContextId = httpx.GetRequestId(r.Context())
					w.WriteHeader(http.StatusOK)
				})
				handler := httpx.RequestIdMiddleware(nextHandler)

				req := httptest.NewRequest(http.MethodGet, "/", nil)
				if tt.inputId != "" {
					req.Header.Set(httpx.RequestIdHeader, tt.inputId)
				}

				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)

				gotHeader := rec.Header().Get(httpx.RequestIdHeader)
				if gotHeader == "" {
					t.Fatalf("request %d: response %s header is empty, want a value", i, httpx.RequestIdHeader)
				}

				// The same id must reach the downstream handler through the context.
				if gotContextId == "" {
					t.Fatalf("request %d: context request id is empty, want %q", i, gotHeader)
				}
				if gotContextId != gotHeader {
					t.Errorf("request %d: context request id = %q, want to match response header %q", i, gotContextId, gotHeader)
				}

				switch {
				case tt.wantGenerated:
					if !generatedIdPattern.MatchString(gotHeader) {
						t.Errorf("request %d: generated request id = %q, want 32 lowercase hex characters", i, gotHeader)
					}
					if gotHeader == "unknown" {
						t.Errorf("request %d: generated request id fell back to %q", i, "unknown")
					}
				default:
					if gotHeader != tt.wantId {
						t.Errorf("request %d: request id = %q, want %q", i, gotHeader, tt.wantId)
					}
				}

				gotIds = append(gotIds, gotHeader)
			}

			if tt.wantDistinctIds && gotIds[0] == gotIds[1] {
				t.Errorf("generated request ids should differ, got %q twice", gotIds[0])
			}
		})
	}
}

func TestGetRequestIdEmptyContext(t *testing.T) {
	if got := httpx.GetRequestId(context.Background()); got != "" {
		t.Errorf("GetRequestId(empty context) = %q, want empty string", got)
	}
}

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
