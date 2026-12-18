// Package auth owns opaque cookie sessions: login, session lookup, and
// logout. Only SHA-256 token digests are stored in SQLite, cookies are
// HttpOnly/SameSite=Strict, and every request rechecks the account status.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"tutor-server/internal/config"
	"tutor-server/internal/errorutil"
	"tutor-server/internal/users"
)

// SessionCookieName is the browser cookie name carrying the opaque session
// token.
const SessionCookieName = "tutor_session"

// SESSION_SECONDS is the seven-day session lifetime.
const SESSION_SECONDS = 604800

// AuthenticatedUser is the identity attached to a valid session cookie.
type AuthenticatedUser struct {
	ID       int64   `json:"id"`
	Username string  `json:"username"`
	Role     string  `json:"role"`
	Language string  `json:"language"`
	Avatar   *string `json:"avatar"`
}

// AvailableLanguage is one selectable learner language exposed to the browser.
type AvailableLanguage struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type authResponse struct {
	Authenticated      bool                `json:"authenticated"`
	User               AuthenticatedUser   `json:"user"`
	AvailableLanguages []AvailableLanguage `json:"available_languages"`
}

// Register mounts the authenticated auth routes on mux. registrationMode
// returns the current configured registration mode at request time.
func Register(mux *http.ServeMux, db *sql.DB, secure bool, registrationMode func() string) {
	mux.HandleFunc("POST /api/auth/login", LoginHandler(db, secure))
	mux.HandleFunc("GET /api/auth/session", SessionHandler(db, secure))
	mux.HandleFunc("POST /api/auth/logout", LogoutHandler(db, secure))
	mux.HandleFunc("GET /api/auth/languages", LanguagesHandler)
	mux.HandleFunc("POST /api/auth/register", RegisterAccountHandler(db, registrationMode))
}

// Login verifies the credentials, creates one session row, and returns the
// opaque token together with the authenticated user and the language list.
func Login(db *sql.DB, username, password string, secure bool) (token string, user AuthenticatedUser, availableLanguages []AvailableLanguage, err error) {
	loginUser, err := users.FindForLogin(db, username)
	if err != nil {
		return "", AuthenticatedUser{}, nil, errors.New("server_error")
	}
	if loginUser == nil || loginUser.Disabled || !loginUser.Approved {
		return "", AuthenticatedUser{}, nil, errors.New("invalid_credentials")
	}
	verified, err := users.VerifyPassword(password, loginUser.PasswordHash)
	if err != nil {
		return "", AuthenticatedUser{}, nil, errors.New("server_error")
	}
	if !verified {
		return "", AuthenticatedUser{}, nil, errors.New("invalid_credentials")
	}
	language, avatar, err := users.ProfileLanguageAndAvatar(db, loginUser.ID)
	if err != nil {
		return "", AuthenticatedUser{}, nil, errors.New("server_error")
	}
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", AuthenticatedUser{}, nil, errors.New("server_error")
	}
	token = base64.RawURLEncoding.EncodeToString(bytes)
	digest := sha256.Sum256([]byte(token))
	now := time.Now().Unix()
	if _, err := db.Exec(
		"INSERT INTO sessions (user_id, token_hash, expires_at, created_at) VALUES (?, ?, ?, ?)",
		loginUser.ID, digest[:], now+SESSION_SECONDS, now,
	); err != nil {
		return "", AuthenticatedUser{}, nil, errors.New("server_error")
	}
	return token, AuthenticatedUser{
		ID:       loginUser.ID,
		Username: loginUser.Username,
		Role:     loginUser.Role,
		Language: language,
		Avatar:   avatar,
	}, registryLanguages(), nil
}

// SessionCookie builds the seven-day HttpOnly session cookie.
func SessionCookie(token string, secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   SESSION_SECONDS,
		Secure:   secure,
	}
}

// RemovalCookie builds the cookie that deletes the session cookie in the
// browser; Go serializes MaxAge < 0 as Max-Age=0.
func RemovalCookie(secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
		Secure:   secure,
	}
}

// Authenticate resolves the request's session cookie to an authenticated
// user, rechecking expiry and the disabled flag on every request.
func Authenticate(db *sql.DB, r *http.Request) (*AuthenticatedUser, error) {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return nil, errors.New("authentication_required")
	}
	digest := sha256.Sum256([]byte(cookie.Value))
	var user AuthenticatedUser
	err = db.QueryRow(
		"SELECT users.id, users.username, users.role, user_profiles.language, user_profiles.avatar FROM sessions JOIN users ON users.id = sessions.user_id JOIN user_profiles ON user_profiles.user_id = users.id WHERE sessions.token_hash = ? AND sessions.expires_at > ? AND users.disabled = 0 AND users.approved = 1",
		digest[:], time.Now().Unix(),
	).Scan(&user.ID, &user.Username, &user.Role, &user.Language, &user.Avatar)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("authentication_required")
	}
	if err != nil {
		return nil, errors.New("server_error")
	}
	if _, ok := users.LanguageFromCode(user.Language); !ok {
		return nil, errors.New("server_error")
	}
	if user.Avatar != nil && !users.ValidAvatar(*user.Avatar) {
		return nil, errors.New("server_error")
	}
	return &user, nil
}

// Logout deletes the session row for the request's token and always returns
// the removal cookie.
func Logout(db *sql.DB, r *http.Request, secure bool) (*http.Cookie, error) {
	removal := RemovalCookie(secure)
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return removal, nil
	}
	digest := sha256.Sum256([]byte(cookie.Value))
	if _, err := db.Exec("DELETE FROM sessions WHERE token_hash = ?", digest[:]); err != nil {
		return removal, errors.New("server_error")
	}
	return removal, nil
}

// LoginHandler serves POST /api/auth/login.
func LoginHandler(db *sql.DB, secure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request loginRequest
		if err := errorutil.ParseJSONBody(r, &request); err != nil {
			errorutil.WriteError(w, http.StatusUnauthorized, "invalid_credentials")
			return
		}
		token, user, languages, err := Login(db, request.Username, request.Password, secure)
		if err != nil {
			if err.Error() == "invalid_credentials" {
				errorutil.WriteError(w, http.StatusUnauthorized, "invalid_credentials")
			} else {
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			}
			return
		}
		http.SetCookie(w, SessionCookie(token, secure))
		errorutil.WriteJSON(w, http.StatusOK, authResponse{
			Authenticated:      true,
			User:               user,
			AvailableLanguages: languages,
		})
	}
}

// SessionHandler serves GET /api/auth/session.
func SessionHandler(db *sql.DB, secure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := Authenticate(db, r)
		if err != nil {
			if err.Error() == "authentication_required" {
				errorutil.WriteError(w, http.StatusUnauthorized, "authentication_required")
			} else {
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			}
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, authResponse{
			Authenticated:      true,
			User:               *user,
			AvailableLanguages: registryLanguages(),
		})
	}
}

// LogoutHandler serves POST /api/auth/logout.
func LogoutHandler(db *sql.DB, secure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		removal, err := Logout(db, r, secure)
		http.SetCookie(w, removal)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func registryLanguages() []AvailableLanguage {
	languages := make([]AvailableLanguage, 0, len(users.LanguageRegistry))
	for _, language := range users.LanguageRegistry {
		languages = append(languages, AvailableLanguage{Code: language.Code, Name: language.Name})
	}
	return languages
}

// LanguagesHandler serves GET /api/auth/languages with the public language list
// used by the registration form.
func LanguagesHandler(w http.ResponseWriter, r *http.Request) {
	errorutil.WriteJSON(w, http.StatusOK, registryLanguages())
}

type registerRequest struct {
	Username string    `json:"username"`
	Password string    `json:"password"`
	Language string    `json:"language"`
	Age      int64     `json:"age"`
	Sex      users.Sex `json:"sex"`
	Avatar   *string   `json:"avatar"`
	TTSVoice string    `json:"tts_voice"`
}

// RegisterAccountHandler serves POST /api/auth/register. It honors the
// configured registration mode: closed rejects, open approves immediately, and
// approval creates a pending account that an administrator must approve.
func RegisterAccountHandler(db *sql.DB, registrationMode func() string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if registrationMode() == config.RegistrationClosed {
			errorutil.WriteError(w, http.StatusForbidden, "registration_closed")
			return
		}
		var request registerRequest
		if err := errorutil.ParseJSONBody(r, &request); err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_registration")
			return
		}
		_, languageOK := users.LanguageFromCode(request.Language)
		if users.ValidateUsername(request.Username) != nil ||
			request.Password == "" ||
			!languageOK ||
			(request.Sex != users.Male && request.Sex != users.Female) ||
			(request.Avatar != nil && !users.ValidAvatar(*request.Avatar)) {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_registration")
			return
		}
		approved := registrationMode() == config.RegistrationOpen
		tx, err := db.Begin()
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		err = users.Create(tx, request.Username, request.Password, users.RoleLearner, users.UserProfile{
			Language: request.Language,
			Age:      request.Age,
			Sex:      request.Sex,
			Avatar:   request.Avatar,
			TTSVoice: request.TTSVoice,
		}, approved)
		if err != nil {
			tx.Rollback()
			if err.Error() == "username already exists" {
				errorutil.WriteError(w, http.StatusConflict, "username_taken")
			} else {
				errorutil.WriteError(w, http.StatusBadRequest, "invalid_registration")
			}
			return
		}
		if err = tx.Commit(); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusCreated, map[string]bool{"approved": approved})
	}
}
