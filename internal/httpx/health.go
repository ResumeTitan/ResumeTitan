package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// Pinger reports whether a dependency (the database) is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler returns the /api/health handler. When a Pinger is supplied the
// endpoint reports 200 only if the dependency is reachable, and a 500 envelope
// otherwise. A nil Pinger keeps the endpoint dependency-free.
func HealthHandler(p Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if p != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()

			if err := p.Ping(ctx); err != nil {
				writeError(w, Internal(ctx, err))
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// HandlePing test function for checking GetRequestId
func HandlePing(w http.ResponseWriter, r *http.Request) {
	reqId := GetRequestId(r.Context())

	slog.Info("handling ping request", "requestId", reqId)
}
