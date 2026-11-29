package httpx

import (
	"context"
	"log/slog"
	"net/http"
)

type ErrorCode string

const (
	CodeBadRequest ErrorCode = "bad_request"
	CodeNotFound   ErrorCode = "not_found"
	CodeTooLarge   ErrorCode = "too_large"
	CodeInternal   ErrorCode = "internal"
)

const msgInternal = "something went wrong"

type APIError struct {
	Code    ErrorCode
	Message string
}

func (e *APIError) Error() string {
	return string(e.Code) + ": " + e.Message
}

var errorStatus = map[ErrorCode]int{
	CodeBadRequest: http.StatusBadRequest,            // 400
	CodeNotFound:   http.StatusNotFound,              // 404
	CodeTooLarge:   http.StatusRequestEntityTooLarge, // 413
	CodeInternal:   http.StatusInternalServerError,   // 500
}

type errorDetail struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}

func writeError(w http.ResponseWriter, e *APIError) {
	if e == nil {
		slog.Error("writeError called with nil error")
		e = &APIError{Code: CodeInternal, Message: msgInternal}
	}

	status, ok := errorStatus[e.Code]
	if !ok {
		// Code with no status mapped for it
		slog.Error("no status mapped for error code", "code", e.Code)
		e = &APIError{Code: CodeInternal, Message: msgInternal}
		status = errorStatus[CodeInternal]
	}

	writeJson(w, status, errorResponse{
		Error: errorDetail{
			Code: e.Code, Message: e.Message,
		},
	})
}

func BadRequest(msg string) *APIError {
	return &APIError{Code: CodeBadRequest, Message: msg}
}

func NotFound(msg string) *APIError {
	return &APIError{Code: CodeNotFound, Message: msg}
}

func TooLarge(msg string) *APIError {
	return &APIError{Code: CodeTooLarge, Message: msg}
}

func Internal(ctx context.Context, err error) *APIError {
	slog.Error("internal error", "err", err, "request_id", GetRequestId(ctx))
	return &APIError{Code: CodeInternal, Message: msgInternal}
}
