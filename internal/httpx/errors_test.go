package httpx_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"resumetitan/internal/httpx"
	"strings"
	"testing"
)

// TestErrorCodeValuesAreStable locks the wire values clients branch on.
// Changing one of these is a breaking API change, so the test spells them out
// rather than comparing against the constants themselves.
func TestErrorCodeValuesAreStable(t *testing.T) {
	tests := []struct {
		name string
		code httpx.ErrorCode
		want string
	}{
		{"bad request", httpx.CodeBadRequest, "bad_request"},
		{"not found", httpx.CodeNotFound, "not_found"},
		{"too large", httpx.CodeTooLarge, "too_large"},
		{"internal", httpx.CodeInternal, "internal"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.code); got != tt.want {
				t.Errorf("code = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestAPIErrorImplementsError proves an *APIError can travel through plain
// error plumbing and be recovered with errors.As, which is how later handler
// packages will return it.
func TestAPIErrorImplementsError(t *testing.T) {
	var err error = httpx.BadRequest("name is required")

	var apiErr *httpx.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("errors.As could not recover an *APIError from %T", err)
	}
	if apiErr.Code != httpx.CodeBadRequest {
		t.Errorf("Code = %q, want %q", apiErr.Code, httpx.CodeBadRequest)
	}
}

func TestAPIErrorString(t *testing.T) {
	e := httpx.NotFound("resume not found")

	if got, want := e.Error(), "not_found: resume not found"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestConstructorsSetCodeAndMessage(t *testing.T) {
	tests := []struct {
		name     string
		err      *httpx.APIError
		wantCode httpx.ErrorCode
		wantMsg  string
	}{
		{"bad request", httpx.BadRequest("name is required"), httpx.CodeBadRequest, "name is required"},
		{"not found", httpx.NotFound("resume not found"), httpx.CodeNotFound, "resume not found"},
		{"too large", httpx.TooLarge("body too large"), httpx.CodeTooLarge, "body too large"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err.Code != tt.wantCode {
				t.Errorf("Code = %q, want %q", tt.err.Code, tt.wantCode)
			}
			if tt.err.Message != tt.wantMsg {
				t.Errorf("Message = %q, want %q", tt.err.Message, tt.wantMsg)
			}
		})
	}
}

// TestInternalHidesCause checks the exported value, not the rendered body:
// Internal must return the internal code with a generic message that does not
// echo the underlying error.
func TestInternalHidesCause(t *testing.T) {
	cause := errors.New(`pq: relation "users" does not exist`)

	got := httpx.Internal(context.Background(), cause)

	if got.Code != httpx.CodeInternal {
		t.Errorf("Code = %q, want %q", got.Code, httpx.CodeInternal)
	}
	if got.Message == "" {
		t.Error("Message is empty; want a generic, non-empty message")
	}
	if strings.Contains(got.Message, cause.Error()) {
		t.Errorf("Message leaks the cause: %q", got.Message)
	}
}

// TestNotFoundHandler covers the API catch-all used for unknown /api routes.
func TestNotFoundHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	httpx.NotFoundHandler(rec, httptest.NewRequest(http.MethodGet, "/api/missing", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	want := `{"error":{"code":"not_found","message":"resource not found"}}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}
