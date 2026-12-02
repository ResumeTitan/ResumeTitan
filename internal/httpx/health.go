package httpx

import (
	"log/slog"
	"net/http"
)

// GetHealth used to track API health status
func GetHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// HandlePing test function for checking GetRequestId
func HandlePing(w http.ResponseWriter, r *http.Request) {
	reqId := GetRequestId(r.Context())

	slog.Info("handling ping request", "requestId", reqId)
}
