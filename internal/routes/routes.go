// Package routes assembles the complete HTTP route surface from the module
// Register functions and wraps it with a panic-recovery middleware. The
// health endpoint reports database readiness, and every other route is
// delegated to its owning module.
package routes

import (
	"database/sql"
	"net/http"

	"tutor-server/internal/admin"
	"tutor-server/internal/assets"
	"tutor-server/internal/auth"
	"tutor-server/internal/conversations"
	"tutor-server/internal/errorutil"
	"tutor-server/internal/learning"
	"tutor-server/internal/projects"
	"tutor-server/internal/settings"
	"tutor-server/internal/state"
	"tutor-server/internal/tts"
)

// Router builds the merged route handler for the assembled application state.
func Router(state *state.AppState) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler(state.DB))
	auth.Register(mux, state.DB, state.SessionCookieSecure, func() string { return state.Cfg.RegistrationMode })
	projects.Register(mux, state.DB, state.AssetStorage)
	assets.Register(mux, state.DB, state.AssetStorage)
	admin.Register(mux, state)
	learning.Register(mux, state)
	conversations.Register(mux, state)
	settings.Register(mux, state.DB)
	tts.Register(mux, state)
	return recoverMiddleware(mux)
}

// healthHandler reports database readiness as {"status":"ok"} or 503
// {"status":"unavailable"}.
func healthHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := db.QueryRow("SELECT 1").Scan(new(int)); err != nil {
			errorutil.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

// recoverMiddleware converts a panicking handler into a 500 server_error
// response while leaving explicit response content types untouched.
func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recover() != nil {
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
