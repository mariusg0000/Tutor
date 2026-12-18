// Package settings serves authenticated per-user layout preference and
// language endpoints. Every query is scoped to the authenticated user, and
// layout ratios are validated before the complete row is upserted.
package settings

import (
	"database/sql"
	"errors"
	"log"
	"math"
	"net/http"

	"tutor-server/internal/auth"
	"tutor-server/internal/errorutil"
	"tutor-server/internal/users"
)

// LayoutPreferences is the complete workspace splitter ratio set.
type LayoutPreferences struct {
	MainSplitRatio  float64 `json:"mainSplitRatio"`
	RightSplitRatio float64 `json:"rightSplitRatio"`
	AssetSplitRatio float64 `json:"assetSplitRatio"`
}

type SoundPreferences struct {
	SoundOn bool `json:"sound_on"`
}

// ValidLayout reports whether every ratio is finite and within its allowed
// range: main/right in [0.25, 0.75] and asset in [0.10, 0.50].
func ValidLayout(p LayoutPreferences) bool {
	return isFinite(p.MainSplitRatio) && p.MainSplitRatio >= 0.25 && p.MainSplitRatio <= 0.75 &&
		isFinite(p.RightSplitRatio) && p.RightSplitRatio >= 0.25 && p.RightSplitRatio <= 0.75 &&
		isFinite(p.AssetSplitRatio) && p.AssetSplitRatio >= 0.10 && p.AssetSplitRatio <= 0.50
}

func isFinite(value float64) bool {
	return !math.IsInf(value, 0) && !math.IsNaN(value)
}

// Register mounts the authenticated settings routes on mux.
func Register(mux *http.ServeMux, db *sql.DB) {
	mux.HandleFunc("GET /api/settings/layout", getLayoutHandler(db))
	mux.HandleFunc("PUT /api/settings/layout", putLayoutHandler(db))
	mux.HandleFunc("PUT /api/settings/language", putLanguageHandler(db))
	mux.HandleFunc("GET /api/settings/sound", getSoundHandler(db))
	mux.HandleFunc("PUT /api/settings/sound", putSoundHandler(db))
}

func getSoundHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		var on bool
		err := db.QueryRow("SELECT sound_on FROM user_sound_preferences WHERE user_id = ?", user.ID).Scan(&on)
		if errors.Is(err, sql.ErrNoRows) {
			on = true
		} else if err != nil {
			log.Printf("settings: sound get failed: %v", err)
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, SoundPreferences{SoundOn: on})
	}
}

func putSoundHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		var preferences SoundPreferences
		if err := errorutil.ParseJSONBody(r, &preferences); err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_sound_preferences")
			return
		}
		if _, err := db.Exec("INSERT INTO user_sound_preferences (user_id, sound_on) VALUES (?, ?) ON CONFLICT(user_id) DO UPDATE SET sound_on = excluded.sound_on", user.ID, preferences.SoundOn); err != nil {
			log.Printf("settings: sound put failed: %v", err)
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, preferences)
	}
}

func getLayoutHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		var preferences LayoutPreferences
		err := db.QueryRow(
			"SELECT main_split_ratio, right_split_ratio, asset_split_ratio FROM user_layout_preferences WHERE user_id = ?",
			user.ID,
		).Scan(&preferences.MainSplitRatio, &preferences.RightSplitRatio, &preferences.AssetSplitRatio)
		if errors.Is(err, sql.ErrNoRows) {
			preferences = LayoutPreferences{MainSplitRatio: 0.5, RightSplitRatio: 0.5, AssetSplitRatio: 0.15}
		} else if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, preferences)
	}
}

func putLayoutHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		var preferences LayoutPreferences
		if err := errorutil.ParseJSONBody(r, &preferences); err != nil || !ValidLayout(preferences) {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_layout_preferences")
			return
		}
		if _, err := db.Exec(
			"INSERT INTO user_layout_preferences (user_id, main_split_ratio, right_split_ratio, asset_split_ratio) VALUES (?, ?, ?, ?) ON CONFLICT(user_id) DO UPDATE SET main_split_ratio = excluded.main_split_ratio, right_split_ratio = excluded.right_split_ratio, asset_split_ratio = excluded.asset_split_ratio",
			user.ID, preferences.MainSplitRatio, preferences.RightSplitRatio, preferences.AssetSplitRatio,
		); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		err := db.QueryRow(
			"SELECT main_split_ratio, right_split_ratio, asset_split_ratio FROM user_layout_preferences WHERE user_id = ?",
			user.ID,
		).Scan(&preferences.MainSplitRatio, &preferences.RightSplitRatio, &preferences.AssetSplitRatio)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, preferences)
	}
}

func putLanguageHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		var request struct {
			Language string `json:"language"`
		}
		if err := errorutil.ParseJSONBody(r, &request); err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_language")
			return
		}
		if _, ok := users.LanguageFromCode(request.Language); !ok {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_language")
			return
		}
		if err := users.SetLanguage(db, user.ID, request.Language); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, map[string]string{"language": request.Language})
	}
}

func requireAuth(db *sql.DB, w http.ResponseWriter, r *http.Request) (*auth.AuthenticatedUser, bool) {
	user, err := auth.Authenticate(db, r)
	if err != nil {
		if err.Error() == "authentication_required" {
			errorutil.WriteError(w, http.StatusUnauthorized, "authentication_required")
		} else {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		}
		return nil, false
	}
	return user, true
}
