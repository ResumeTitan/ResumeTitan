package httpx_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"resumetitan/internal/httpx"
	"strings"
	"testing"
)

// captureLogs redirects the default slog logger into an in-memory JSON buffer
// for the duration of the test. The returned function decodes the captured
// lines into records (ordered oldest first).
func captureLogs(t *testing.T) func() []map[string]any {
	t.Helper()

	var buf bytes.Buffer
	original := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(original) })

	return func() []map[string]any {
		var records []map[string]any
		for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			if line == "" {
				continue
			}
			var record map[string]any
			if err := json.Unmarshal([]byte(line), &record); err != nil {
				t.Fatalf("failed to decode log line %q: %v", line, err)
			}
			records = append(records, record)
		}
		return records
	}
}

func TestLoggingMiddleware(t *testing.T) {
	tests := []struct {
		name       string
		next       http.HandlerFunc
		wantStatus int
		wantBytes  float64
		wantLevel  string
	}{
		{
			name:       "success logs info and defaults to 200",
			next:       func(w http.ResponseWriter, r *http.Request) {},
			wantStatus: http.StatusOK,
			wantBytes:  0,
			wantLevel:  "INFO",
		},
		{
			name:       "client error logs warn",
			next:       func(w http.ResponseWriter, r *http.Request) { http.Error(w, "nope", http.StatusNotFound) },
			wantStatus: http.StatusNotFound,
			wantBytes:  float64(len("nope\n")),
			wantLevel:  "WARN",
		},
		{
			name:       "server error logs error",
			next:       func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom", http.StatusInternalServerError) },
			wantStatus: http.StatusInternalServerError,
			wantBytes:  float64(len("boom\n")),
			wantLevel:  "ERROR",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			handler := httpx.LoggingMiddleware(tt.next)

			req := httptest.NewRequest(http.MethodGet, "/api/thing", nil)
			req.RemoteAddr = "203.0.113.7:54321"
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			records := logs()
			if len(records) != 1 {
				t.Fatalf("log records = %d, want 1", len(records))
			}
			record := records[0]

			if record["msg"] != "http request" {
				t.Errorf("msg = %v, want %q", record["msg"], "http request")
			}
			if record["level"] != tt.wantLevel {
				t.Errorf("level = %v, want %q", record["level"], tt.wantLevel)
			}
			if record["method"] != http.MethodGet {
				t.Errorf("method = %v, want %q", record["method"], http.MethodGet)
			}
			if record["path"] != "/api/thing" {
				t.Errorf("path = %v, want %q", record["path"], "/api/thing")
			}
			if record["status"] != float64(tt.wantStatus) {
				t.Errorf("status = %v, want %d", record["status"], tt.wantStatus)
			}
			if record["bytes"] != tt.wantBytes {
				t.Errorf("bytes = %v, want %v", record["bytes"], tt.wantBytes)
			}
			if record["remote_addr"] != "203.0.113.7:54321" {
				t.Errorf("remote_addr = %v, want %q", record["remote_addr"], "203.0.113.7:54321")
			}
			if _, ok := record["duration_ms"]; !ok {
				t.Errorf("missing duration_ms attribute: %v", record)
			}
		})
	}
}

// TestLoggingMiddlewareIncludesRequestId checks that the request id set by
// RequestIdMiddleware flows into the access log when the two are composed.
func TestLoggingMiddlewareIncludesRequestId(t *testing.T) {
	logs := captureLogs(t)

	handler := httpx.RequestIdMiddleware(httpx.LoggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest(http.MethodGet, "/api/thing", nil)
	req.Header.Set(httpx.RequestIdHeader, "abc123")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	records := logs()
	if len(records) != 1 {
		t.Fatalf("log records = %d, want 1", len(records))
	}
	if got := records[0]["request_id"]; got != "abc123" {
		t.Errorf("logged request_id = %v, want %q", got, "abc123")
	}
}
