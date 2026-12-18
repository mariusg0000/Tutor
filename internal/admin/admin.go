// WHAT: Provides authenticated administrator HTTP operations for user accounts and safe settings.
// HOW: Every handler requires an administrator, never accepts or returns provider secrets, and persists settings atomically before replacing live configuration.
package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"tutor-server/internal/achievements"
	"tutor-server/internal/ai/catalog"
	ai "tutor-server/internal/ai/providers"
	"tutor-server/internal/assets"
	"tutor-server/internal/auth"
	"tutor-server/internal/config"
	"tutor-server/internal/errorutil"
	"tutor-server/internal/state"
	"tutor-server/internal/tts"
	"tutor-server/internal/users"
)

func Register(mux *http.ServeMux, st *state.AppState) {
	mux.HandleFunc("GET /api/admin/users", func(w http.ResponseWriter, r *http.Request) { listUsers(st, w, r) })
	mux.HandleFunc("POST /api/admin/users", func(w http.ResponseWriter, r *http.Request) { createUser(st, w, r) })
	mux.HandleFunc("PATCH /api/admin/users/{id}", func(w http.ResponseWriter, r *http.Request) { patchUser(st, w, r) })
	mux.HandleFunc("GET /api/admin/users/{id}", func(w http.ResponseWriter, r *http.Request) { userDetailHandler(st, w, r) })
	mux.HandleFunc("DELETE /api/admin/users/{id}", func(w http.ResponseWriter, r *http.Request) { deleteUser(st, w, r) })
	mux.HandleFunc("POST /api/admin/users/{id}/approve", func(w http.ResponseWriter, r *http.Request) { approveUser(st, w, r) })
	mux.HandleFunc("GET /api/admin/settings", func(w http.ResponseWriter, r *http.Request) { getSettings(st, w, r) })
	mux.HandleFunc("PUT /api/admin/settings", func(w http.ResponseWriter, r *http.Request) { putSettings(st, w, r) })
	mux.HandleFunc("GET /api/admin/ai/models", func(w http.ResponseWriter, r *http.Request) { listAIModels(st, w, r) })
	mux.HandleFunc("GET /api/admin/stats", func(w http.ResponseWriter, r *http.Request) { getStats(st, w, r) })
}

type adminUsageDay struct {
	Date     string `json:"date"`
	Requests int64  `json:"requests"`
	Tokens   int64  `json:"tokens"`
}

type adminUserUsage struct {
	Requests int64           `json:"requests"`
	Tokens   int64           `json:"tokens"`
	Days     []adminUsageDay `json:"days"`
}

type adminProjectInfo struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
	Archived     bool   `json:"archived"`
	LessonLinked bool   `json:"lesson_linked"`
}

type adminLessonSessionInfo struct {
	LessonID    string `json:"lesson_id"`
	Status      string `json:"status"`
	CurrentStep string `json:"current_step"`
	StartedAt   int64  `json:"started_at"`
	UpdatedAt   int64  `json:"updated_at"`
	CompletedAt *int64 `json:"completed_at"`
}

type adminUserDetail struct {
	User         users.AdminUser          `json:"user"`
	CreatedAt    string                   `json:"created_at"`
	Achievements string                   `json:"achievements"`
	Usage        adminUserUsage           `json:"usage"`
	Projects     []adminProjectInfo       `json:"projects"`
	Lessons      []adminLessonSessionInfo `json:"lesson_sessions"`
}

func requireAdmin(st *state.AppState, r *http.Request) (*auth.AuthenticatedUser, bool) {
	user, err := auth.Authenticate(st.DB, r)
	if err != nil {
		if err.Error() == "authentication_required" {
			errorutil.WriteError(rw(r), http.StatusUnauthorized, "authentication_required")
		}
		return nil, false
	}
	if user.Role != users.RoleAdmin {
		errorutil.WriteError(rw(r), http.StatusForbidden, "admin_required")
		return nil, false
	}
	return user, true
}

type responseWriterKey struct{}

func rw(r *http.Request) http.ResponseWriter {
	return r.Context().Value(responseWriterKey{}).(http.ResponseWriter)
}
func authorized(st *state.AppState, w http.ResponseWriter, r *http.Request) (*auth.AuthenticatedUser, bool) {
	return requireAdmin(st, r.WithContext(context.WithValue(r.Context(), responseWriterKey{}, w)))
}

func decode(r *http.Request, value any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(value)
}

func listUsers(st *state.AppState, w http.ResponseWriter, r *http.Request) {
	if _, ok := authorized(st, w, r); !ok {
		return
	}
	result, err := users.ListUsers(st.DB)
	if err != nil {
		errorutil.WriteError(w, 500, "server_error")
		return
	}
	if result == nil {
		result = make([]users.AdminUser, 0)
	}
	errorutil.WriteJSON(w, 200, result)
}

type createRequest struct {
	Username, Password, Role string
	Language                 string    `json:"language"`
	Age                      int64     `json:"age"`
	Sex                      users.Sex `json:"sex"`
	Avatar                   *string   `json:"avatar"`
	TTSVoice                 string    `json:"tts_voice"`
}

func createUser(st *state.AppState, w http.ResponseWriter, r *http.Request) {
	if _, ok := authorized(st, w, r); !ok {
		return
	}
	var req createRequest
	if decode(r, &req) != nil {
		errorutil.WriteError(w, 400, "invalid_user")
		return
	}
	_, languageOK := users.LanguageFromCode(req.Language)
	if users.ValidateUsername(req.Username) != nil || req.Password == "" || (req.Role != users.RoleAdmin && req.Role != users.RoleLearner) || !languageOK || (req.Sex != users.Male && req.Sex != users.Female) || (req.Avatar != nil && !users.ValidAvatar(*req.Avatar)) {
		errorutil.WriteError(w, 400, "invalid_user")
		return
	}
	tx, err := st.DB.Begin()
	if err != nil {
		errorutil.WriteError(w, 500, "server_error")
		return
	}
	err = users.Create(tx, req.Username, req.Password, req.Role, users.UserProfile{Language: req.Language, Age: req.Age, Sex: req.Sex, Avatar: req.Avatar, TTSVoice: req.TTSVoice}, true)
	if err != nil {
		tx.Rollback()
		if err.Error() == "username already exists" {
			errorutil.WriteError(w, 409, "username_taken")
		} else {
			errorutil.WriteError(w, 400, "invalid_user")
		}
		return
	}
	if err = tx.Commit(); err != nil {
		errorutil.WriteError(w, 500, "server_error")
		return
	}
	result, err := users.GetUserByID(st.DB, findUserID(st.DB, req.Username))
	if err != nil {
		errorutil.WriteError(w, 500, "server_error")
		return
	}
	errorutil.WriteJSON(w, 201, result)
}

func findUserID(db *sql.DB, username string) int64 {
	var id int64
	_ = db.QueryRow("SELECT id FROM users WHERE username = ?", username).Scan(&id)
	return id
}

type patchRequest struct {
	Language *string    `json:"language"`
	Age      *int64     `json:"age"`
	Sex      *users.Sex `json:"sex"`
	Avatar   **string   `json:"avatar"`
	TTSVoice *string    `json:"tts_voice"`
	Role     *string    `json:"role"`
	Disabled *bool      `json:"disabled"`
	Password *string    `json:"password"`
}

func patchUser(st *state.AppState, w http.ResponseWriter, r *http.Request) {
	if _, ok := authorized(st, w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		errorutil.WriteError(w, 404, "user_not_found")
		return
	}
	user, err := users.GetUserByID(st.DB, id)
	if errors.Is(err, sql.ErrNoRows) {
		errorutil.WriteError(w, 404, "user_not_found")
		return
	}
	if err != nil {
		errorutil.WriteError(w, 500, "server_error")
		return
	}
	var req patchRequest
	if decode(r, &req) != nil {
		errorutil.WriteError(w, 400, "invalid_user")
		return
	}
	if req.Language != nil || req.Age != nil || req.Sex != nil || req.Avatar != nil || req.TTSVoice != nil {
		profile, e := users.ProfileByID(st.DB, id)
		if e != nil {
			errorutil.WriteError(w, 500, "server_error")
			return
		}
		if req.Language != nil {
			profile.Language = *req.Language
		}
		if req.Age != nil {
			profile.Age = *req.Age
		}
		if req.Sex != nil {
			profile.Sex = *req.Sex
		}
		if req.Avatar != nil {
			profile.Avatar = *req.Avatar
		}
		if req.TTSVoice != nil {
			profile.TTSVoice = *req.TTSVoice
		}
		if err = users.UpdateProfile(st.DB, id, profile.Language, profile.Age, profile.Sex, profile.Avatar, profile.TTSVoice); err != nil {
			errorutil.WriteError(w, 400, "invalid_user")
			return
		}
	}
	if req.Role != nil {
		if err = users.SetRole(st.DB, id, *req.Role); err != nil {
			errorutil.WriteError(w, 400, "invalid_user")
			return
		}
	}
	if req.Disabled != nil {
		err = users.SetDisabled(st.DB, user.Username, *req.Disabled)
	}
	if err == nil && req.Password != nil {
		err = users.SetPassword(st.DB, user.Username, *req.Password)
	}
	if err != nil {
		errorutil.WriteError(w, 400, "invalid_user")
		return
	}
	result, err := users.GetUserByID(st.DB, id)
	if err != nil {
		errorutil.WriteError(w, 500, "server_error")
		return
	}
	errorutil.WriteJSON(w, 200, result)
}

func deleteUser(st *state.AppState, w http.ResponseWriter, r *http.Request) {
	admin, ok := authorized(st, w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		errorutil.WriteError(w, 404, "user_not_found")
		return
	}
	if id == admin.ID {
		errorutil.WriteError(w, 400, "cannot_delete_self")
		return
	}
	if _, err = users.GetUserByID(st.DB, id); errors.Is(err, sql.ErrNoRows) {
		errorutil.WriteError(w, 404, "user_not_found")
		return
	}
	if err != nil {
		errorutil.WriteError(w, 500, "server_error")
		return
	}
	if err = assets.DeleteUserAssets(st.DB, st.AssetStorage, id); err != nil {
		errorutil.WriteError(w, 500, "server_error")
		return
	}
	if err = users.DeleteUser(st.DB, id); err != nil {
		errorutil.WriteError(w, 500, "server_error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func approveUser(st *state.AppState, w http.ResponseWriter, r *http.Request) {
	if _, ok := authorized(st, w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		errorutil.WriteError(w, http.StatusNotFound, "user_not_found")
		return
	}
	if _, err = users.GetUserByID(st.DB, id); errors.Is(err, sql.ErrNoRows) {
		errorutil.WriteError(w, http.StatusNotFound, "user_not_found")
		return
	}
	if err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	if err = users.SetApproved(st.DB, id, true); err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	result, err := users.GetUserByID(st.DB, id)
	if err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	errorutil.WriteJSON(w, http.StatusOK, result)
}

type safeAPIKeys struct {
	OpenCodeGo  bool `json:"opencode_go"`
	CommandCode bool `json:"commandcode"`
}

type safeChatGpt struct {
	Endpoint      string `json:"endpoint"`
	Authenticated bool   `json:"authenticated"`
	ClientVersion string `json:"client_version"`
	Originator    string `json:"originator"`
}

type safeAISettings struct {
	Provider          string       `json:"provider"`
	Model             string       `json:"model"`
	DailyTokenLimit   int64        `json:"daily_token_limit"`
	APIKeysConfigured safeAPIKeys  `json:"api_keys_configured"`
	ChatGpt           *safeChatGpt `json:"chatgpt"`
}

type safeSettings struct {
	BindAddress         string                     `json:"bind_address"`
	DatabasePath        string                     `json:"database_path"`
	AssetStoragePath    string                     `json:"asset_storage_path"`
	SessionCookieSecure bool                       `json:"session_cookie_secure"`
	TTSQuotaProject     string                     `json:"tts_quota_project"`
	RegistrationMode    string                     `json:"registration_mode"`
	AI                  *safeAISettings            `json:"ai"`
	TTSVoices           map[string]tts.VoiceOption `json:"tts_voices"`
}

func safe(st *state.AppState) safeSettings {
	s := safeSettings{BindAddress: st.Cfg.BindAddress, DatabasePath: st.Cfg.DatabasePath, AssetStoragePath: st.Cfg.AssetStoragePath, SessionCookieSecure: st.Cfg.SessionCookieSecure, TTSQuotaProject: st.Cfg.TTSQuotaProject, RegistrationMode: st.Cfg.RegistrationMode, TTSVoices: tts.VoiceOptions()}
	if a := st.Cfg.AI; a != nil {
		aiSettings := &safeAISettings{
			Provider:        a.Provider,
			Model:           a.Model,
			DailyTokenLimit: a.DailyTokenLimit,
			APIKeysConfigured: safeAPIKeys{
				OpenCodeGo:  a.APIKeys[config.AIProviderOpenCodeGo] != "",
				CommandCode: a.APIKeys[config.AIProviderCommandCode] != "",
			},
		}
		if c := a.ChatGptSubscription; c != nil {
			aiSettings.ChatGpt = &safeChatGpt{Endpoint: c.Endpoint, Authenticated: c.AccessToken != "", ClientVersion: c.ClientVersion, Originator: c.Originator}
		}
		s.AI = aiSettings
	}
	return s
}
func getSettings(st *state.AppState, w http.ResponseWriter, r *http.Request) {
	if _, ok := authorized(st, w, r); ok {
		errorutil.WriteJSON(w, 200, safe(st))
	}
}

type apiKeysUpdate struct {
	OpenCodeGo  *string `json:"opencode_go"`
	CommandCode *string `json:"commandcode"`
}
type aiUpdate struct {
	Provider        *string        `json:"provider"`
	Model           *string        `json:"model"`
	DailyTokenLimit *int64         `json:"daily_token_limit"`
	APIKeys         *apiKeysUpdate `json:"api_keys"`
}
type settingsUpdate struct {
	BindAddress         *string   `json:"bind_address"`
	DatabasePath        *string   `json:"database_path"`
	AssetStoragePath    *string   `json:"asset_storage_path"`
	SessionCookieSecure *bool     `json:"session_cookie_secure"`
	TTSQuotaProject     *string   `json:"tts_quota_project"`
	RegistrationMode    *string   `json:"registration_mode"`
	AI                  *aiUpdate `json:"ai"`
}

func putSettings(st *state.AppState, w http.ResponseWriter, r *http.Request) {
	if _, ok := authorized(st, w, r); !ok {
		return
	}
	var req settingsUpdate
	if decode(r, &req) != nil {
		errorutil.WriteError(w, 400, "invalid_settings")
		return
	}
	candidate := *st.Cfg
	candidate.AI = cloneAI(st.Cfg.AI)
	if req.BindAddress != nil {
		candidate.BindAddress = *req.BindAddress
	}
	if req.DatabasePath != nil {
		candidate.DatabasePath = *req.DatabasePath
	}
	if req.AssetStoragePath != nil {
		candidate.AssetStoragePath = *req.AssetStoragePath
	}
	if req.SessionCookieSecure != nil {
		candidate.SessionCookieSecure = *req.SessionCookieSecure
	}
	if req.TTSQuotaProject != nil {
		candidate.TTSQuotaProject = *req.TTSQuotaProject
	}
	if req.RegistrationMode != nil {
		candidate.RegistrationMode = *req.RegistrationMode
	}
	if req.AI != nil {
		if candidate.AI == nil {
			candidate.AI = &config.AIConfig{}
		}
		if req.AI.Provider != nil {
			candidate.AI.Provider = *req.AI.Provider
		}
		if req.AI.Model != nil {
			candidate.AI.Model = *req.AI.Model
		}
		if req.AI.DailyTokenLimit != nil {
			candidate.AI.DailyTokenLimit = *req.AI.DailyTokenLimit
		}
		if req.AI.APIKeys != nil {
			if candidate.AI.APIKeys == nil {
				candidate.AI.APIKeys = map[string]string{}
			}
			if req.AI.APIKeys.OpenCodeGo != nil && *req.AI.APIKeys.OpenCodeGo != "" {
				candidate.AI.APIKeys[config.AIProviderOpenCodeGo] = *req.AI.APIKeys.OpenCodeGo
			}
			if req.AI.APIKeys.CommandCode != nil && *req.AI.APIKeys.CommandCode != "" {
				candidate.AI.APIKeys[config.AIProviderCommandCode] = *req.AI.APIKeys.CommandCode
			}
		}
	}
	if err := candidate.Validate(); err != nil {
		errorutil.WriteError(w, 400, "invalid_settings")
		return
	}
	newProvider, err := buildProvider(&candidate, st.ConfigPath, st.Catalog)
	if err != nil {
		errorutil.WriteError(w, 400, "invalid_settings")
		return
	}
	if err := candidate.WriteAtomic(st.ConfigPath); err != nil {
		errorutil.WriteError(w, 500, "server_error")
		return
	}
	*st.Cfg = candidate
	st.AI.SetProvider(newProvider)
	errorutil.WriteJSON(w, 200, safe(st))
}

func cloneAI(a *config.AIConfig) *config.AIConfig {
	if a == nil {
		return nil
	}
	c := *a
	if a.APIKeys != nil {
		c.APIKeys = make(map[string]string, len(a.APIKeys))
		for provider, key := range a.APIKeys {
			c.APIKeys[provider] = key
		}
	}
	if a.ChatGptSubscription != nil {
		credentials := *a.ChatGptSubscription
		c.ChatGptSubscription = &credentials
	}
	return &c
}

func buildProvider(cfg *config.Config, configPath string, cat *catalog.Service) (ai.Provider, error) {
	if cfg.AI == nil {
		return nil, nil
	}
	switch cfg.AI.Provider {
	case config.AIProviderChatGpt:
		return ai.New(cfg, configPath)
	case config.AIProviderOpenCodeGo, config.AIProviderCommandCode:
		return ai.NewOpenAICompatible(cfg.AI, cat)
	}
	return nil, &ai.ProviderError{Kind: ai.ProviderConfiguration}
}

func listAIModels(st *state.AppState, w http.ResponseWriter, r *http.Request) {
	if _, ok := authorized(st, w, r); !ok {
		return
	}
	providerID := r.URL.Query().Get("provider")
	switch providerID {
	case config.AIProviderChatGpt:
		if _, ok := st.AI.Provider().(*ai.ChatGptProvider); !ok {
			errorutil.WriteError(w, http.StatusBadGateway, "provider_unavailable")
			return
		}
	case config.AIProviderOpenCodeGo, config.AIProviderCommandCode:
	default:
		errorutil.WriteError(w, http.StatusBadRequest, "invalid_settings")
		return
	}
	models, err := st.Catalog.List(r.Context(), providerID)
	if err != nil {
		errorutil.WriteError(w, http.StatusBadGateway, "provider_unavailable")
		return
	}
	type modelJSON struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		ContextLimit   int64  `json:"context_limit"`
		OutputLimit    int64  `json:"output_limit"`
		SupportsTools  bool   `json:"supports_tools"`
		SupportsVision bool   `json:"supports_vision"`
	}
	result := make([]modelJSON, 0, len(models))
	for _, model := range models {
		result = append(result, modelJSON{
			ID:             model.ID,
			Name:           model.Name,
			ContextLimit:   model.ContextLimit,
			OutputLimit:    model.OutputLimit,
			SupportsTools:  model.SupportsTools,
			SupportsVision: model.SupportsVision,
		})
	}
	errorutil.WriteJSON(w, http.StatusOK, map[string]any{"models": result})
}

type statsUsers struct {
	Total    int64 `json:"total"`
	Admins   int64 `json:"admins"`
	Learners int64 `json:"learners"`
	Disabled int64 `json:"disabled"`
}

type statsProjects struct {
	Total    int64 `json:"total"`
	Archived int64 `json:"archived"`
}

type statsSessions struct {
	Total     int64 `json:"total"`
	Completed int64 `json:"completed"`
}

type statsAssets struct {
	Count int64 `json:"count"`
	Bytes int64 `json:"bytes"`
}

type statsDay struct {
	Date     string `json:"date"`
	Requests int64  `json:"requests"`
	Tokens   int64  `json:"tokens"`
}

type statsAIUsage struct {
	Requests int64      `json:"requests"`
	Tokens   int64      `json:"tokens"`
	Days     []statsDay `json:"days"`
}

type adminStats struct {
	Users          statsUsers    `json:"users"`
	Projects       statsProjects `json:"projects"`
	LessonSessions statsSessions `json:"lesson_sessions"`
	Assets         statsAssets   `json:"assets"`
	AIUsage        statsAIUsage  `json:"ai_usage"`
}

func getStats(st *state.AppState, w http.ResponseWriter, r *http.Request) {
	if _, ok := authorized(st, w, r); !ok {
		return
	}
	loc, err := time.LoadLocation("Europe/Bucharest")
	if err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	now := time.Now().In(loc)
	startDate := now.AddDate(0, 0, -13).Format("2006-01-02")

	var result adminStats
	if err = st.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(role = 'admin'), 0), COALESCE(SUM(role = 'learner'), 0), COALESCE(SUM(disabled), 0) FROM users").Scan(&result.Users.Total, &result.Users.Admins, &result.Users.Learners, &result.Users.Disabled); err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	if err = st.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(archived), 0) FROM projects").Scan(&result.Projects.Total, &result.Projects.Archived); err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	if err = st.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(status = 'completed'), 0) FROM lesson_sessions").Scan(&result.LessonSessions.Total, &result.LessonSessions.Completed); err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	if err = st.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(size_bytes), 0) FROM assets").Scan(&result.Assets.Count, &result.Assets.Bytes); err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	if err = st.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(total_tokens), 0) FROM ai_usage").Scan(&result.AIUsage.Requests, &result.AIUsage.Tokens); err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}

	type dayTotals struct{ requests, tokens int64 }
	byDate := make(map[string]dayTotals)
	rows, err := st.DB.Query("SELECT local_date, COUNT(*), COALESCE(SUM(total_tokens), 0) FROM ai_usage WHERE local_date >= ? GROUP BY local_date", startDate)
	if err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	for rows.Next() {
		var date string
		var totals dayTotals
		if err = rows.Scan(&date, &totals.requests, &totals.tokens); err != nil {
			rows.Close()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		byDate[date] = totals
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	rows.Close()
	result.AIUsage.Days = make([]statsDay, 0, 14)
	for i := 13; i >= 0; i-- {
		date := now.AddDate(0, 0, -i).Format("2006-01-02")
		totals := byDate[date]
		result.AIUsage.Days = append(result.AIUsage.Days, statsDay{Date: date, Requests: totals.requests, Tokens: totals.tokens})
	}
	errorutil.WriteJSON(w, http.StatusOK, result)
}

func userDetailHandler(st *state.AppState, w http.ResponseWriter, r *http.Request) {
	if _, ok := authorized(st, w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		errorutil.WriteError(w, http.StatusNotFound, "user_not_found")
		return
	}
	user, err := users.GetUserByID(st.DB, id)
	if errors.Is(err, sql.ErrNoRows) {
		errorutil.WriteError(w, http.StatusNotFound, "user_not_found")
		return
	}
	if err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}

	result := adminUserDetail{
		User:     *user,
		Projects: make([]adminProjectInfo, 0),
		Lessons:  make([]adminLessonSessionInfo, 0),
	}
	if err = st.DB.QueryRow("SELECT created_at FROM users WHERE id = ?", id).Scan(&result.CreatedAt); err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	result.Achievements, err = achievements.Load(st.DB, id)
	if err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	if err = st.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(total_tokens), 0) FROM ai_usage WHERE user_id = ?", id).Scan(&result.Usage.Requests, &result.Usage.Tokens); err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}

	loc, err := time.LoadLocation("Europe/Bucharest")
	if err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	now := time.Now().In(loc)
	startDate := now.AddDate(0, 0, -13).Format("2006-01-02")
	type dayTotals struct{ requests, tokens int64 }
	byDate := make(map[string]dayTotals)
	rows, err := st.DB.Query("SELECT local_date, COUNT(*), COALESCE(SUM(total_tokens), 0) FROM ai_usage WHERE user_id = ? AND local_date >= ? GROUP BY local_date", id, startDate)
	if err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	for rows.Next() {
		var date string
		var totals dayTotals
		if err = rows.Scan(&date, &totals.requests, &totals.tokens); err != nil {
			rows.Close()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		byDate[date] = totals
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	rows.Close()
	result.Usage.Days = make([]adminUsageDay, 0, 14)
	for i := 13; i >= 0; i-- {
		date := now.AddDate(0, 0, -i).Format("2006-01-02")
		totals := byDate[date]
		result.Usage.Days = append(result.Usage.Days, adminUsageDay{Date: date, Requests: totals.requests, Tokens: totals.tokens})
	}

	rows, err = st.DB.Query("SELECT id, name, created_at, updated_at, archived, EXISTS(SELECT 1 FROM lesson_sessions WHERE lesson_sessions.project_id = projects.id) FROM projects WHERE user_id = ? ORDER BY updated_at DESC, id DESC", id)
	if err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	for rows.Next() {
		var project adminProjectInfo
		if err = rows.Scan(&project.ID, &project.Name, &project.CreatedAt, &project.UpdatedAt, &project.Archived, &project.LessonLinked); err != nil {
			rows.Close()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		result.Projects = append(result.Projects, project)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	rows.Close()

	rows, err = st.DB.Query("SELECT lesson_id, status, current_step, started_at, updated_at, completed_at FROM lesson_sessions WHERE user_id = ? ORDER BY started_at DESC, id DESC", id)
	if err != nil {
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	for rows.Next() {
		var lesson adminLessonSessionInfo
		if err = rows.Scan(&lesson.LessonID, &lesson.Status, &lesson.CurrentStep, &lesson.StartedAt, &lesson.UpdatedAt, &lesson.CompletedAt); err != nil {
			rows.Close()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		result.Lessons = append(result.Lessons, lesson)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		return
	}
	rows.Close()
	errorutil.WriteJSON(w, http.StatusOK, result)
}
