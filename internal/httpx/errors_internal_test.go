package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type errorsTest struct {
	name       string
	err        *APIError
	wantStatus int
	wantBody   string
}

func TestWriteErrors(t *testing.T) {
	tests := []errorsTest{
		{
			name:       "bad request",
			err:        BadRequest("name is required"),
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":{"code":"bad_request","message":"name is required"}}` + "\n",
		},
		{
			name:       "not found",
			err:        NotFound("resume not found"),
			wantStatus: http.StatusNotFound,
			wantBody:   `{"error":{"code":"not_found","message":"resume not found"}}` + "\n",
		},
		{
			name:       "too large",
			err:        TooLarge("body too large"),
			wantStatus: http.StatusRequestEntityTooLarge,
			wantBody:   `{"error":{"code":"too_large","message":"body too large"}}` + "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeError(rec, tt.err)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}
			if got := rec.Body.String(); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}
		})
	}
}

func TestEveryCodeHasStatus(t *testing.T) {
	for _, code := range []ErrorCode{CodeBadRequest, CodeNotFound, CodeTooLarge, CodeInternal} {
		if _, ok := errorStatus[code]; !ok {
			t.Errorf("error code %q has no mapped status", code)
		}
	}
}

func TestInternalDoesNotLeak(t *testing.T) {
	secret := `pq: relation "users" does not exist`
	rec := httptest.NewRecorder()
	writeError(rec, Internal(context.Background(), errors.New(secret)))

	body := rec.Body.String()
	if strings.Contains(body, "pq:") || strings.Contains(body, "goroutine") {
		t.Errorf("internal error leaked detail: %s", body)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}

func TestWriteErrorUnmappedCodeFailsClosed(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, &APIError{Code: "invalid", Message: "should not reach the client"})

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	want := `{"error":{"code":"internal","message":"something went wrong"}}` + "\n"
	got := rec.Body.String()
	if got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if strings.Contains(got, "invalid") || strings.Contains(got, "should not reach") {
		t.Errorf("unmapped code leaked to client: %s", got)
	}
}

func TestWriteErrorNilFailsClosed(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, nil)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	want := `{"error":{"code":"internal","message":"something went wrong"}}` + "\n"
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}
