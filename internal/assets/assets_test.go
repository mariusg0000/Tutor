package assets

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"tutor-server/internal/auth"
)

const (
	testToken      = "asset-test-token"
	testAssetID    = "11111111-1111-4111-8111-111111111111"
	testStorageKey = "22222222-2222-4222-8222-222222222222"
)

func assetTestState(t *testing.T, includeForeign bool) (*sql.DB, *AssetStorage, *http.ServeMux) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open returned error: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`
CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    username TEXT NOT NULL COLLATE NOCASE UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'learner' CHECK (role IN ('admin','learner')),
    disabled INTEGER NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
    approved INTEGER NOT NULL DEFAULT 1 CHECK (approved IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE sessions (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash BLOB NOT NULL UNIQUE,
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE TABLE assets (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scope TEXT NOT NULL CHECK(scope IN ('user', 'project')),
    project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
    logical_path TEXT NOT NULL CHECK(length(logical_path) > 0),
    media_type TEXT NOT NULL,
    size_bytes INTEGER NOT NULL CHECK(size_bytes >= 0),
    sha256 TEXT NOT NULL CHECK(length(sha256) = 43 AND sha256 NOT GLOB '*[^A-Za-z0-9_-]*'),
    storage_key TEXT NOT NULL UNIQUE,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    CHECK((scope = 'user' AND project_id IS NULL) OR (scope = 'project' AND project_id IS NOT NULL))
);
CREATE TABLE user_profiles (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    language TEXT NOT NULL,
    age INTEGER NOT NULL,
    sex TEXT NOT NULL CHECK (sex IN ('male', 'female')),
    avatar TEXT CHECK (avatar IS NULL OR avatar IN ('boy01', 'boy02', 'boy03', 'boy04', 'boy05', 'girl01', 'girl02', 'girl03', 'girl04', 'girl05')),
    tts_voice TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);`); err != nil {
		t.Fatalf("create tables returned error: %v", err)
	}
	for _, user := range []struct {
		id   int
		name string
	}{{1, "one"}, {2, "two"}} {
		if _, err := db.Exec("INSERT INTO users (id, username, password_hash, role, disabled, approved) VALUES (?, ?, '', 'learner', 0, 1)", user.id, user.name); err != nil {
			t.Fatalf("insert user returned error: %v", err)
		}
		if _, err := db.Exec("INSERT INTO user_profiles (user_id, language, age, sex) VALUES (?, 'en', 10, 'male')", user.id); err != nil {
			t.Fatalf("insert profile returned error: %v", err)
		}
	}
	digest := sha256.Sum256([]byte(testToken))
	if _, err := db.Exec("INSERT INTO sessions (user_id, token_hash, expires_at, created_at) VALUES (1, ?, ?, ?)", digest[:], time.Now().Add(time.Hour).Unix(), time.Now().Unix()); err != nil {
		t.Fatalf("insert session returned error: %v", err)
	}
	content := []byte("asset-content")
	hash := sha256.Sum256(content)
	encodedHash := base64.RawURLEncoding.EncodeToString(hash[:])
	assetID := testAssetID
	userID := 1
	if includeForeign {
		assetID, userID = "33333333-3333-4333-8333-333333333333", 2
	}
	if _, err := db.Exec("INSERT INTO assets (id, user_id, scope, project_id, logical_path, media_type, size_bytes, sha256, storage_key, created_at, updated_at) VALUES (?, ?, 'user', NULL, 'sprite.png', 'image/png', ?, ?, ?, ?, ?)", assetID, userID, len(content), encodedHash, testStorageKey, time.Now().Unix(), time.Now().Unix()); err != nil {
		t.Fatalf("insert asset returned error: %v", err)
	}
	storage := &AssetStorage{Root: t.TempDir()}
	if !includeForeign {
		if err := storage.Write(1, testStorageKey, content); err != nil {
			t.Fatalf("storage.Write returned error: %v", err)
		}
	}
	mux := http.NewServeMux()
	Register(mux, db, storage)
	return db, storage, mux
}

func TestAssetContentRequiresAuthentication(t *testing.T) {
	_, _, mux := assetTestState(t, false)
	record := httptest.NewRecorder()
	mux.ServeHTTP(record, httptest.NewRequest(http.MethodGet, "/api/assets/"+testAssetID+"/content", nil))
	if record.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", record.Code, http.StatusUnauthorized)
	}
}

func TestAssetContentRejectsForeignAsset(t *testing.T) {
	_, _, mux := assetTestState(t, true)
	request := httptest.NewRequest(http.MethodGet, "/api/assets/33333333-3333-4333-8333-333333333333/content", nil)
	request.AddCookie(auth.SessionCookie(testToken, false))
	record := httptest.NewRecorder()
	mux.ServeHTTP(record, request)
	if record.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", record.Code, http.StatusNotFound)
	}
	if strings.Contains(record.Body.String(), "asset-content") {
		t.Fatal("foreign response contains asset bytes")
	}
}

func TestAssetContentReturnsOwnedBytes(t *testing.T) {
	_, _, mux := assetTestState(t, false)
	request := httptest.NewRequest(http.MethodGet, "/api/assets/"+testAssetID+"/content", nil)
	request.AddCookie(auth.SessionCookie(testToken, false))
	record := httptest.NewRecorder()
	mux.ServeHTTP(record, request)
	if record.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", record.Code, http.StatusOK)
	}
	if record.Body.String() != "asset-content" {
		t.Fatalf("body = %q, want %q", record.Body.String(), "asset-content")
	}
	if record.Header().Get("Content-Type") != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", record.Header().Get("Content-Type"))
	}
	if record.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", record.Header().Get("X-Content-Type-Options"))
	}
	if record.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", record.Header().Get("Cache-Control"))
	}
}
