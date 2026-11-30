package httpx

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type decodeTarget struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

func TestDecodeJSON(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		want     decodeTarget
		wantCode ErrorCode // empty means success
		wantMsg  string
	}{
		{
			name: "valid object",
			body: `{"name":"Ada","age":36}`,
			want: decodeTarget{Name: "Ada", Age: 36},
		},
		{
			name:     "empty body",
			body:     "",
			wantCode: CodeBadRequest,
			wantMsg:  "request body is empty",
		},
		{
			name:     "unknown field",
			body:     `{"name":"Ada","age":36,"nickname":"x"}`,
			wantCode: CodeBadRequest,
			wantMsg:  `unknown field "nickname"`,
		},
		{
			name:     "invalid json",
			body:     `{"name":1,}`,
			wantCode: CodeBadRequest,
			wantMsg:  "request body contains invalid JSON",
		},
		{
			// Truncated input surfaces as io.ErrUnexpectedEOF, not a
			// *json.SyntaxError, so it lands on the generic parse message.
			name:     "truncated json",
			body:     `{"name":`,
			wantCode: CodeBadRequest,
			wantMsg:  "request body could not be parsed",
		},
		{
			name:     "wrong type names the field",
			body:     `{"name":"Ada","age":"old"}`,
			wantCode: CodeBadRequest,
			wantMsg:  `field "age" has an invalid value`,
		},
		{
			// A top-level type mismatch carries no field name.
			name:     "top-level type mismatch",
			body:     `"hello"`,
			wantCode: CodeBadRequest,
			wantMsg:  "request body has a field with an invalid value",
		},
		{
			name:     "trailing data",
			body:     `{"name":"Ada","age":36}{"name":"Grace"}`,
			wantCode: CodeBadRequest,
			wantMsg:  "request body must contain single JSON object",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/thing", strings.NewReader(tt.body))
			var got decodeTarget

			apiErr := decodeJSON(req, &got)

			if tt.wantCode == "" {
				if apiErr != nil {
					t.Fatalf("decodeJSON() = %v, want nil", apiErr)
				}
				if got != tt.want {
					t.Errorf("decoded = %+v, want %+v", got, tt.want)
				}
				return
			}

			if apiErr == nil {
				t.Fatal("decodeJSON() = nil, want an error")
			}
			if apiErr.Code != tt.wantCode {
				t.Errorf("Code = %q, want %q", apiErr.Code, tt.wantCode)
			}
			if apiErr.Message != tt.wantMsg {
				t.Errorf("Message = %q, want %q", apiErr.Message, tt.wantMsg)
			}
		})
	}
}

func TestDecodeJSONOversizedBody(t *testing.T) {
	// A valid JSON body, truncated by the reader limit, so the decoder hits
	// http.MaxBytesError mid-value rather than a syntax error.
	body := `{"name":"` + strings.Repeat("a", 100) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/thing", nil)
	req.Body = http.MaxBytesReader(httptest.NewRecorder(), io.NopCloser(strings.NewReader(body)), 20)

	var got decodeTarget
	apiErr := decodeJSON(req, &got)

	if apiErr == nil {
		t.Fatal("decodeJSON() = nil, want an error")
	}
	if apiErr.Code != CodeTooLarge {
		t.Errorf("Code = %q, want %q", apiErr.Code, CodeTooLarge)
	}
}

func TestDecodeError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode ErrorCode
		wantMsg  string
	}{
		{
			name:     "too large",
			err:      &http.MaxBytesError{Limit: 10},
			wantCode: CodeTooLarge,
			wantMsg:  "request body too large",
		},
		{
			name:     "empty",
			err:      io.EOF,
			wantCode: CodeBadRequest,
			wantMsg:  "request body is empty",
		},
		{
			name:     "unrecognized",
			err:      errors.New("boom"),
			wantCode: CodeBadRequest,
			wantMsg:  "request body could not be parsed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			apiErr := decodeError(tt.err)

			if apiErr.Code != tt.wantCode {
				t.Errorf("Code = %q, want %q", apiErr.Code, tt.wantCode)
			}
			if apiErr.Message != tt.wantMsg {
				t.Errorf("Message = %q, want %q", apiErr.Message, tt.wantMsg)
			}
		})
	}
}
