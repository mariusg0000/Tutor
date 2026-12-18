// Package users owns local user password hashing and account administration.
// Usernames are validated
// before storing only Argon2id PHC hashes in SQLite, and learner profiles are
// typed against the ten-language registry and ten avatar codes.
package users

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Language identifies one supported learner language by its exact lowercase code.
type Language struct {
	Code       string
	Name       string
	PromptName string
}

// LanguageRegistry lists the ten supported learner languages in registry order.
var LanguageRegistry = []Language{
	{Code: "ro", Name: "Română", PromptName: "Romanian"},
	{Code: "en", Name: "English", PromptName: "English"},
	{Code: "de", Name: "Deutsch", PromptName: "German"},
	{Code: "fr", Name: "Français", PromptName: "French"},
	{Code: "es", Name: "Español", PromptName: "Spanish"},
	{Code: "it", Name: "Italiano", PromptName: "Italian"},
	{Code: "pt", Name: "Português", PromptName: "Portuguese"},
	{Code: "pl", Name: "Polski", PromptName: "Polish"},
	{Code: "nl", Name: "Nederlands", PromptName: "Dutch"},
	{Code: "hu", Name: "Magyar", PromptName: "Hungarian"},
}

// LanguageFromCode returns the registry entry for an exact lowercase code.
func LanguageFromCode(code string) (*Language, bool) {
	for i := range LanguageRegistry {
		if LanguageRegistry[i].Code == code {
			return &LanguageRegistry[i], true
		}
	}
	return nil, false
}

// LanguagePromptName returns the provider prompt name for a code, or "" when
// the code is not in the registry.
func LanguagePromptName(code string) string {
	if language, ok := LanguageFromCode(code); ok {
		return language.PromptName
	}
	return ""
}

// Sex identifies the learner's supported profile sex value.
type Sex string

const (
	Male   Sex = "male"
	Female Sex = "female"
)

const (
	RoleAdmin   = "admin"
	RoleLearner = "learner"
)

// UserProfile contains the complete learner profile stored in SQLite. Decode
// with json.Decoder.DisallowUnknownFields; an omitted avatar decodes to nil.
type UserProfile struct {
	Language string  `json:"language"`
	Age      int64   `json:"age"`
	Sex      Sex     `json:"sex"`
	Avatar   *string `json:"avatar"`
	TTSVoice string  `json:"tts_voice,omitempty"`
}

// AvatarCodes lists the ten selectable learner profile avatar codes.
var AvatarCodes = [10]string{"boy01", "boy02", "boy03", "boy04", "boy05", "girl01", "girl02", "girl03", "girl04", "girl05"}

// ValidAvatar reports whether code is one of the ten exact avatar codes.
func ValidAvatar(code string) bool {
	for _, avatar := range AvatarCodes {
		if avatar == code {
			return true
		}
	}
	return false
}

// ValidateUsername checks the username shape: 3..=32 bytes, first byte an
// ASCII lowercase letter, remaining bytes ASCII lowercase letters, digits,
// '_', or '-'.
func ValidateUsername(username string) error {
	bytes := []byte(username)
	if len(bytes) < 3 || len(bytes) > 32 || !isASCIILower(bytes[0]) {
		return errors.New("invalid username")
	}
	for _, b := range bytes[1:] {
		if !(isASCIILower(b) || isASCIIDigit(b) || b == '_' || b == '-') {
			return errors.New("invalid username")
		}
	}
	return nil
}

func isASCIILower(b byte) bool {
	return b >= 'a' && b <= 'z'
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// HashPassword derives an Argon2id PHC string from password using a fresh
// 16-byte random salt, m=19456, t=2, p=1, and a 32-byte key.
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
	return fmt.Sprintf("$argon2id$v=19$m=19456,t=2,p=1$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash)), nil
}

// VerifyPassword checks password against an Argon2id PHC string produced by
// HashPassword. A wrong password returns (false, nil); a malformed encoding
// returns an error.
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false, errors.New("malformed password hash")
	}
	memory, time, parallelism, err := parseParams(parts[3])
	if err != nil {
		return false, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errors.New("malformed password hash")
	}
	hash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, errors.New("malformed password hash")
	}
	if parallelism < 1 || time < 1 || memory < 8*uint32(parallelism) || len(hash) < 4 {
		return false, errors.New("malformed password hash")
	}
	computed := argon2.IDKey([]byte(password), salt, time, memory, parallelism, uint32(len(hash)))
	if subtle.ConstantTimeCompare(computed, hash) == 1 {
		return true, nil
	}
	return false, nil
}

func parseParams(params string) (memory, time uint32, parallelism uint8, err error) {
	for _, param := range strings.Split(params, ",") {
		keyValue := strings.SplitN(param, "=", 2)
		if len(keyValue) != 2 {
			return 0, 0, 0, errors.New("malformed password hash")
		}
		value, parseErr := strconv.ParseUint(keyValue[1], 10, 32)
		if parseErr != nil {
			return 0, 0, 0, errors.New("malformed password hash")
		}
		switch keyValue[0] {
		case "m":
			memory = uint32(value)
		case "t":
			time = uint32(value)
		case "p":
			parallelism = uint8(value)
		default:
			return 0, 0, 0, errors.New("malformed password hash")
		}
	}
	return memory, time, parallelism, nil
}

// Create inserts one password-authenticated user and its complete profile in
// the caller's transaction so both rows commit together. approved controls
// whether the account may sign in before administrator approval.
func Create(tx *sql.Tx, username, password, role string, profile UserProfile, approved bool) error {
	if err := ValidateUsername(username); err != nil {
		return err
	}
	if role != RoleAdmin && role != RoleLearner {
		return errors.New("invalid role")
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO users (username, password_hash, role, approved) VALUES (?, ?, ?, ?)", username, passwordHash, role, boolToInt(approved)); err != nil {
		if isUniqueViolation(err) {
			return errors.New("username already exists")
		}
		return err
	}
	_, err = tx.Exec(
		"INSERT INTO user_profiles (user_id, language, age, sex, avatar, tts_voice) VALUES ((SELECT id FROM users WHERE username = ?), ?, ?, ?, ?, ?)",
		username, profile.Language, profile.Age, string(profile.Sex), profile.Avatar, profile.TTSVoice,
	)
	return err
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// LoginUser is the row needed to authenticate a session.
type LoginUser struct {
	ID           int64
	Username     string
	PasswordHash string
	Role         string
	Disabled     bool
	Approved     bool
}

// AdminUser contains the account and profile fields exposed to administration.
type AdminUser struct {
	ID       int64   `json:"id"`
	Username string  `json:"username"`
	Role     string  `json:"role"`
	Disabled bool    `json:"disabled"`
	Approved bool    `json:"approved"`
	Language string  `json:"language"`
	Age      int64   `json:"age"`
	Sex      Sex     `json:"sex"`
	Avatar   *string `json:"avatar"`
	TTSVoice string  `json:"tts_voice,omitempty"`
}

// FindForLogin loads the login row for username case-insensitively, returning
// (nil, nil) when no user matches.
func FindForLogin(db *sql.DB, username string) (*LoginUser, error) {
	var user LoginUser
	err := db.QueryRow(
		"SELECT id, username, password_hash, role, disabled, approved FROM users WHERE username = ? COLLATE NOCASE",
		username,
	).Scan(&user.ID, &user.Username, &user.PasswordHash, &user.Role, &user.Disabled, &user.Approved)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

const adminUserQuery = "SELECT users.id, users.username, users.role, users.disabled, users.approved, user_profiles.language, user_profiles.age, user_profiles.sex, user_profiles.avatar, user_profiles.tts_voice FROM users JOIN user_profiles ON user_profiles.user_id = users.id"

// ListUsers returns all users and their profiles ordered by username.
func ListUsers(db *sql.DB) ([]AdminUser, error) {
	rows, err := db.Query(adminUserQuery + " ORDER BY users.username")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []AdminUser
	for rows.Next() {
		var user AdminUser
		if err := rows.Scan(&user.ID, &user.Username, &user.Role, &user.Disabled, &user.Approved, &user.Language, &user.Age, &user.Sex, &user.Avatar, &user.TTSVoice); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return users, nil
}

// GetUserByID returns one user and profile by account ID.
func GetUserByID(db *sql.DB, id int64) (*AdminUser, error) {
	var user AdminUser
	err := db.QueryRow(adminUserQuery+" WHERE users.id = ?", id).Scan(
		&user.ID, &user.Username, &user.Role, &user.Disabled, &user.Approved, &user.Language, &user.Age, &user.Sex, &user.Avatar, &user.TTSVoice,
	)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// UpdateProfile replaces the editable profile fields for one user.
func UpdateProfile(db *sql.DB, id int64, language string, age int64, sex Sex, avatar *string, ttsVoice string) error {
	if _, ok := LanguageFromCode(language); !ok {
		return fmt.Errorf("invalid language: %s", language)
	}
	if sex != Male && sex != Female {
		return errors.New("invalid sex")
	}
	if avatar != nil && !ValidAvatar(*avatar) {
		return fmt.Errorf("invalid avatar: %s", *avatar)
	}
	_, err := db.Exec("UPDATE user_profiles SET language=?, age=?, sex=?, avatar=?, tts_voice=? WHERE user_id=?", language, age, string(sex), avatar, ttsVoice, id)
	return err
}

// SetRole changes one user's account role.
func SetRole(db *sql.DB, id int64, role string) error {
	if role != RoleAdmin && role != RoleLearner {
		return errors.New("invalid role")
	}
	_, err := db.Exec("UPDATE users SET role=? WHERE id=?", role, id)
	return err
}

// DeleteUser removes one user and its cascaded dependent rows.
func DeleteUser(db *sql.DB, id int64) error {
	_, err := db.Exec("DELETE FROM users WHERE id=?", id)
	return err
}

// ProfileByID loads the complete profile for a user ID.
func ProfileByID(db *sql.DB, id int64) (UserProfile, error) {
	var profile UserProfile
	err := db.QueryRow("SELECT language, age, sex, avatar, tts_voice FROM user_profiles WHERE user_id=?", id).Scan(
		&profile.Language, &profile.Age, &profile.Sex, &profile.Avatar, &profile.TTSVoice,
	)
	return profile, err
}

// ProfileLanguageAndAvatar loads the profile language and avatar for userID,
// validating both against their registries.
func ProfileLanguageAndAvatar(db *sql.DB, userID int64) (string, *string, error) {
	var language string
	var avatar *string
	err := db.QueryRow(
		"SELECT language, avatar FROM user_profiles WHERE user_id = ?",
		userID,
	).Scan(&language, &avatar)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, errors.New("user not found")
	}
	if err != nil {
		return "", nil, err
	}
	if _, ok := LanguageFromCode(language); !ok {
		return "", nil, fmt.Errorf("invalid language: %s", language)
	}
	if avatar != nil && !ValidAvatar(*avatar) {
		return "", nil, fmt.Errorf("invalid avatar: %s", *avatar)
	}
	return language, avatar, nil
}

// Profile loads the complete profile for username case-insensitively,
// validating language, sex, and avatar values.
func Profile(db *sql.DB, username string) (UserProfile, error) {
	var profile UserProfile
	err := db.QueryRow(
		"SELECT user_profiles.language, user_profiles.age, user_profiles.sex, user_profiles.avatar, user_profiles.tts_voice FROM users JOIN user_profiles ON user_profiles.user_id = users.id WHERE users.username = ? COLLATE NOCASE",
		username,
	).Scan(&profile.Language, &profile.Age, &profile.Sex, &profile.Avatar, &profile.TTSVoice)
	if errors.Is(err, sql.ErrNoRows) {
		return UserProfile{}, errors.New("user not found")
	}
	if err != nil {
		return UserProfile{}, err
	}
	if profile.Sex != Male && profile.Sex != Female {
		return UserProfile{}, errors.New("invalid sex")
	}
	if _, ok := LanguageFromCode(profile.Language); !ok {
		return UserProfile{}, fmt.Errorf("invalid language: %s", profile.Language)
	}
	if profile.Avatar != nil && !ValidAvatar(*profile.Avatar) {
		return UserProfile{}, fmt.Errorf("invalid avatar: %s", *profile.Avatar)
	}
	return profile, nil
}

// SetLanguage updates the profile language for userID.
func SetLanguage(db *sql.DB, userID int64, code string) error {
	result, err := db.Exec(
		"UPDATE user_profiles SET language = ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?",
		code, userID,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("user not found")
	}
	return nil
}

// SetPassword replaces the password hash for username and revokes all of the
// user's sessions in one transaction.
func SetPassword(db *sql.DB, username, password string) error {
	if err := ValidateUsername(username); err != nil {
		return err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(
		"UPDATE users SET password_hash = ?, updated_at = CURRENT_TIMESTAMP WHERE username = ?",
		passwordHash, username,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("user not found")
	}
	if _, err := tx.Exec("DELETE FROM sessions WHERE user_id IN (SELECT id FROM users WHERE username = ?)", username); err != nil {
		return err
	}
	return tx.Commit()
}

// SetAvatar updates the profile avatar for username in the caller's
// transaction.
func SetAvatar(tx *sql.Tx, username string, avatar string) error {
	result, err := tx.Exec(
		"UPDATE user_profiles SET avatar = ?, updated_at = CURRENT_TIMESTAMP WHERE user_id IN (SELECT id FROM users WHERE username = ?)",
		avatar, username,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("user not found")
	}
	return nil
}

// SetDisabled updates the disabled flag for username, revoking all sessions
// when disabling, in one transaction.
func SetDisabled(db *sql.DB, username string, disabled bool) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(
		"UPDATE users SET disabled = ?, updated_at = CURRENT_TIMESTAMP WHERE username = ?",
		disabled, username,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("user not found")
	}
	if disabled {
		if _, err := tx.Exec("DELETE FROM sessions WHERE user_id IN (SELECT id FROM users WHERE username = ?)", username); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetApproved updates the approval flag for userID, controlling whether the
// account may sign in.
func SetApproved(db *sql.DB, userID int64, approved bool) error {
	result, err := db.Exec(
		"UPDATE users SET approved = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?",
		boolToInt(approved), userID,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("user not found")
	}
	return nil
}
