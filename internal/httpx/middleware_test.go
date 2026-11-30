package httpx_test

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"resumetitan/internal/httpx"
	"strings"
	"testing"
)

type requestIdTest struct {
	name            string
	inputId         string // inbound X-Request-ID value ("" = not sent)
	wantId          string // exact expected id ("" when a fresh one is generated)
	wantGenerated   bool   // expect a newly generated, well-formed id
	wantDistinctIds bool   // send two requests and require different ids
}

func TestRequestIdMiddleware(t *testing.T) {
	generatedIdPattern := regexp.MustCompile(`^[0-9a-f]{32}$`)

	tests := []requestIdTest{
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

type securityHeadersTest struct {
	name         string
	setupRequest func(*http.Request)
	expectHSTS   bool
}

func TestSecurityHeadersMiddleware(t *testing.T) {
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := httpx.SecurityHeadersMiddleware(nextHandler)

	tests := []securityHeadersTest{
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

func TestRecoveryMiddlewareRecoversPanic(t *testing.T) {
	logs := captureLogs(t)

	handler := httpx.RecoveryMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("kaboom")
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	wantBody := `{"error":{"code":"internal","message":"something went wrong"}}`
	if got := rec.Body.String(); got != wantBody {
		t.Errorf("body = %q, want %q", got, wantBody)
	}
	// The generic response must not leak the panic value to the client.
	if strings.Contains(rec.Body.String(), "kaboom") {
		t.Errorf("response body leaked panic value: %q", rec.Body.String())
	}

	// Recovery must re-arm: the handler keeps serving after a panic.
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if rec2.Code != http.StatusInternalServerError {
		t.Errorf("second request status = %d, want %d", rec2.Code, http.StatusInternalServerError)
	}

	records := logs()
	if len(records) != 2 {
		t.Fatalf("log records = %d, want 2", len(records))
	}
	record := records[0]
	if record["msg"] != "panic recovered" {
		t.Errorf("log msg = %v, want %q", record["msg"], "panic recovered")
	}
	if record["level"] != "ERROR" {
		t.Errorf("log level = %v, want ERROR", record["level"])
	}
	if record["error"] != "kaboom" {
		t.Errorf("log error = %v, want %q", record["error"], "kaboom")
	}
	if record["method"] != http.MethodGet {
		t.Errorf("log method = %v, want %q", record["method"], http.MethodGet)
	}
	if stack, _ := record["stack"].(string); !strings.Contains(stack, "goroutine") {
		t.Errorf("log stack = %v, want a goroutine trace", record["stack"])
	}
}

func TestRecoveryMiddlewarePassesThrough(t *testing.T) {
	handler := httpx.RecoveryMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("hi"))
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusTeapot {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusTeapot)
	}
	if got := rec.Body.String(); got != "hi" {
		t.Errorf("body = %q, want %q", got, "hi")
	}
}

type maxBodySizeTest struct {
	name           string
	body           string
	contentLength  int64 // -1 simulates an unknown/chunked length
	maxBytes       int64
	wantStatus     int
	wantNextCalled bool
}

func TestMaxBodySizeMiddleware(t *testing.T) {
	const maxBytes = 10

	tests := []maxBodySizeTest{
		{
			name:           "body under limit passes",
			body:           "hello",
			maxBytes:       maxBytes,
			wantStatus:     http.StatusOK,
			wantNextCalled: true,
		},
		{
			name:           "body exactly at limit passes",
			body:           strings.Repeat("a", maxBytes),
			maxBytes:       maxBytes,
			wantStatus:     http.StatusOK,
			wantNextCalled: true,
		},
		{
			name:           "content length over limit rejected before handler",
			body:           strings.Repeat("a", maxBytes+1),
			maxBytes:       maxBytes,
			wantStatus:     http.StatusRequestEntityTooLarge,
			wantNextCalled: false,
		},
		{
			name:           "unknown length over limit rejected by reader",
			body:           strings.Repeat("a", maxBytes+1),
			contentLength:  -1,
			maxBytes:       maxBytes,
			wantStatus:     http.StatusRequestEntityTooLarge,
			wantNextCalled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var nextCalled bool
			var received []byte

			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				body, err := io.ReadAll(r.Body)
				if err != nil {
					var maxErr *http.MaxBytesError
					if errors.As(err, &maxErr) {
						http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
						return
					}
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				received = body
				w.WriteHeader(http.StatusOK)
			})
			handler := httpx.MaxBodySizeMiddleware(tt.maxBytes)(next)

			req := httptest.NewRequest(http.MethodPost, "/api/thing", strings.NewReader(tt.body))
			if tt.contentLength != 0 {
				req.ContentLength = tt.contentLength
			}

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if nextCalled != tt.wantNextCalled {
				t.Errorf("next called = %v, want %v", nextCalled, tt.wantNextCalled)
			}
			if tt.wantStatus == http.StatusOK && string(received) != tt.body {
				t.Errorf("handler received %q, want %q", received, tt.body)
			}
		})
	}
}

func TestCrossOriginProtection(t *testing.T) {
	handler := http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name    string
		method  string
		headers map[string]string
		want    int
	}{
		{
			name:    "same-origin POST allowed",
			method:  http.MethodPost,
			headers: map[string]string{"Sec-Fetch-Site": "same-origin"},
			want:    http.StatusOK,
		},
		{
			name:    "cross-site POST rejected",
			method:  http.MethodPost,
			headers: map[string]string{"Sec-Fetch-Site": "cross-site"},
			want:    http.StatusForbidden,
		},
		{
			name:    "same-site POST rejected",
			method:  http.MethodPost,
			headers: map[string]string{"Sec-Fetch-Site": "same-site"},
			want:    http.StatusForbidden,
		},
		{
			name:    "cross-origin POST via Origin rejected",
			method:  http.MethodPost,
			headers: map[string]string{"Origin": "https://evil.example"},
			want:    http.StatusForbidden,
		},
		{
			name:    "same-origin POST via Origin allowed",
			method:  http.MethodPost,
			headers: map[string]string{"Origin": "http://example.com"},
			want:    http.StatusOK,
		},
		{
			name:    "request without fetch metadata allowed",
			method:  http.MethodPost,
			headers: nil,
			want:    http.StatusOK,
		},
		{
			name:    "cross-site GET allowed",
			method:  http.MethodGet,
			headers: map[string]string{"Sec-Fetch-Site": "cross-site"},
			want:    http.StatusOK,
		},
		{
			name:    "cross-site OPTIONS allowed",
			method:  http.MethodOptions,
			headers: map[string]string{"Sec-Fetch-Site": "cross-site"},
			want:    http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "http://example.com/api/thing", nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
