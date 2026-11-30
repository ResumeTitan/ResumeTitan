package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

func writeJSON(w http.ResponseWriter, status int, data any) {
	body, err := json.Marshal(data)
	if err != nil {
		slog.Error("encode json response", "err", err)
		body, _ = json.Marshal(errorResponse{
			Error: errorDetail{
				Code: CodeInternal, Message: msgInternal,
			},
		})
		status = errorStatus[CodeInternal]
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		slog.Error("write json response", "err", err)
	}
}

func writeNoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}
