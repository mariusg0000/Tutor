// Package state assembles the shared application runtime: the SQLite pool,
// the embedded lesson catalog, the AI usage runtime, the asset storage, the
// configuration path, and the session cookie security flag. It exposes
// narrow accessor methods so learning and conversations consume their local
// runtime interfaces without importing this package.
package state

import (
	"database/sql"

	"tutor-server/internal/ai/catalog"
	"tutor-server/internal/assets"
	"tutor-server/internal/config"
	"tutor-server/internal/learning"
	"tutor-server/internal/usage"
	"tutor-server/internal/users"
)

// AppState is the assembled server runtime handed to the route surface.
type AppState struct {
	DB                  *sql.DB
	Cfg                 *config.Config
	Lessons             *learning.LessonCatalog
	AI                  *usage.AiRuntime
	Catalog             *catalog.Service
	AssetStorage        *assets.AssetStorage
	ConfigPath          string
	SessionCookieSecure bool
}

// UserProfile returns the SQLite profile for username.
func (s *AppState) UserProfile(username string) (*users.UserProfile, bool) {
	profile, err := users.Profile(s.DB, username)
	if err != nil {
		return nil, false
	}
	return &profile, true
}

// Database returns the shared SQLite pool.
func (s *AppState) Database() *sql.DB {
	return s.DB
}

// AIRuntime returns the AI usage runtime.
func (s *AppState) AIRuntime() *usage.AiRuntime {
	return s.AI
}

// LessonCatalog returns the embedded lesson catalog.
func (s *AppState) LessonCatalog() *learning.LessonCatalog {
	return s.Lessons
}

// Assets returns the asset storage.
func (s *AppState) Assets() *assets.AssetStorage {
	return s.AssetStorage
}

// QuotaProject returns the configured Google TTS quota project.
func (s *AppState) QuotaProject() string {
	return s.Cfg.TTSQuotaProject
}

// CookieSecure reports whether session cookies are marked Secure.
func (s *AppState) CookieSecure() bool {
	return s.SessionCookieSecure
}
