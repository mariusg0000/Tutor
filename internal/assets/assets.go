// WHAT: Owns authenticated learner asset metadata and user-scoped opaque storage.
// HOW: Database ownership checks precede metadata operations; physical objects use opaque UUID names.
package assets

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"tutor-server/internal/auth"
	"tutor-server/internal/errorutil"
)

const (
	MAX_FILE_BYTES      = 10 * 1024 * 1024
	MAX_GLOBAL_BYTES    = 100 * 1024 * 1024
	MAX_GLOBAL_COUNT    = 200
	MAX_PATH_BYTES      = 240
	MAX_COMPONENT_BYTES = 128
	DEFAULT_MEDIA_TYPE  = "application/octet-stream"
)

// AssetStorage stores opaque asset objects under root/<userID>/<uuid>.
type AssetStorage struct{ Root string }

func Initialize(root string) error { return os.MkdirAll(root, 0o755) }

func (s *AssetStorage) path(userID int64, storageKey string) (string, error) {
	key, err := uuid.Parse(storageKey)
	if err != nil {
		return "", errors.New("invalid")
	}
	return filepath.Join(s.Root, strconv.FormatInt(userID, 10), key.String()), nil
}

func (s *AssetStorage) Write(userID int64, storageKey string, content []byte) error {
	path, err := s.path(userID, storageKey)
	if err != nil {
		return err
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	temporary := filepath.Join(directory, uuid.New().String())
	file, err := os.Create(temporary)
	if err != nil {
		return err
	}
	if _, err := file.Write(content); err != nil {
		file.Close()
		os.Remove(temporary)
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		os.Remove(temporary)
		return err
	}
	if err := file.Close(); err != nil {
		os.Remove(temporary)
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		os.Remove(temporary)
		return err
	}
	return nil
}

func (s *AssetStorage) Read(userID int64, storageKey string) ([]byte, error) {
	path, err := s.path(userID, storageKey)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func (s *AssetStorage) Remove(userID int64, storageKey string) error {
	path, err := s.path(userID, storageKey)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// DeleteUserAssets removes every opaque object owned by userID before the
// account row is deleted.
func DeleteUserAssets(db *sql.DB, storage *AssetStorage, userID int64) error {
	rows, err := db.Query("SELECT storage_key FROM assets WHERE user_id = ?", userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var storageKey string
		if err := rows.Scan(&storageKey); err != nil {
			return err
		}
		if err := storage.Remove(userID, storageKey); err != nil {
			return err
		}
	}
	return rows.Err()
}

type AssetSummary struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	MediaType string `json:"media_type"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}

func ValidateComponent(s string) error {
	if s == "" || s == "." || s == ".." || strings.ContainsAny(s, "/\\\x00") {
		return errors.New("invalid")
	}
	return nil
}

func ValidatePrivatePath(s string) error {
	if s == "" || strings.HasPrefix(s, "/") || strings.ContainsAny(s, "\\\x00") || len(s) > MAX_PATH_BYTES {
		return errors.New("invalid")
	}
	for _, component := range strings.Split(s, "/") {
		if component == "" || component == "." || component == ".." || len(component) > MAX_COMPONENT_BYTES {
			return errors.New("invalid")
		}
	}
	return nil
}

type AssetRecord struct {
	ID, StorageKey string
	SizeBytes      int64
	SHA256         string
}

func Record(path, mediaType string, content []byte) (AssetRecord, error) {
	digest := sha256.Sum256(content)
	return AssetRecord{ID: uuid.New().String(), StorageKey: uuid.New().String(), SizeBytes: int64(len(content)), SHA256: base64.RawURLEncoding.EncodeToString(digest[:])}, nil
}

func withinGlobal(count, bytes int64) bool {
	return count <= MAX_GLOBAL_COUNT && bytes <= MAX_GLOBAL_BYTES
}

func Register(mux *http.ServeMux, db *sql.DB, storage *AssetStorage) {
	mux.HandleFunc("GET /api/assets", listAssetsHandler(db))
	mux.HandleFunc("GET /api/assets/{asset_id}/content", assetContentHandler(db, storage))
	mux.HandleFunc("POST /api/assets", createAssetHandler(db, storage))
	mux.HandleFunc("DELETE /api/assets/{asset_id}", deleteAssetHandler(db, storage))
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

func assetID(r *http.Request) (string, bool) {
	id := r.PathValue("asset_id")
	if _, err := uuid.Parse(id); err != nil {
		return "", false
	}
	return id, true
}

func writeAssetError(w http.ResponseWriter, err error) {
	switch err.Error() {
	case "invalid":
		errorutil.WriteError(w, http.StatusBadRequest, "invalid_asset")
	case "too_large":
		errorutil.WriteError(w, http.StatusRequestEntityTooLarge, "asset_too_large")
	case "limit":
		errorutil.WriteError(w, http.StatusConflict, "storage_limit")
	case "conflict":
		errorutil.WriteError(w, http.StatusConflict, "asset_revision_conflict")
	case "not_found":
		errorutil.WriteError(w, http.StatusNotFound, "not_found")
	default:
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
	}
}

type upload struct {
	Filename, MediaType string
	Bytes               []byte
}

func readUpload(r *http.Request) (upload, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return upload{}, errors.New("invalid")
	}
	var result upload
	found := false
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return upload{}, errors.New("invalid")
		}
		if part.FormName() != "file" {
			continue
		}
		if found {
			return upload{}, errors.New("invalid")
		}
		found = true
		result.Filename, result.MediaType = part.FileName(), part.Header.Get("Content-Type")
		if result.MediaType == "" {
			result.MediaType = DEFAULT_MEDIA_TYPE
		}
		var buffer bytes.Buffer
		if _, err := io.Copy(&buffer, part); err != nil {
			return upload{}, errors.New("invalid")
		}
		result.Bytes = buffer.Bytes()
	}
	if !found || len(result.Bytes) > MAX_FILE_BYTES {
		if found && len(result.Bytes) > MAX_FILE_BYTES {
			return upload{}, errors.New("too_large")
		}
		return upload{}, errors.New("invalid")
	}
	if strings.ContainsAny(result.Filename, "\\\x00") {
		return upload{}, errors.New("invalid")
	}
	if idx := strings.LastIndex(result.Filename, "/"); idx >= 0 {
		result.Filename = result.Filename[idx+1:]
	}
	return result, nil
}

func listAssetsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		rows, err := db.Query("SELECT id, logical_path, media_type, size_bytes, sha256 FROM assets WHERE user_id = ? AND scope = 'user' ORDER BY logical_path, id", user.ID)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		defer rows.Close()
		assets := make([]AssetSummary, 0)
		for rows.Next() {
			var summary AssetSummary
			if err := rows.Scan(&summary.ID, &summary.Path, &summary.MediaType, &summary.SizeBytes, &summary.SHA256); err != nil {
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			assets = append(assets, summary)
		}
		if err := rows.Err(); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, assets)
	}
}

func createAssetHandler(db *sql.DB, storage *AssetStorage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		upload, err := readUpload(r)
		if err != nil {
			writeAssetError(w, err)
			return
		}
		if err := ValidateComponent(upload.Filename); err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_asset")
			return
		}
		record, err := Record(upload.Filename, upload.MediaType, upload.Bytes)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		tx, err := db.Begin()
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		var exists int64
		err = tx.QueryRow("SELECT 1 FROM assets WHERE user_id = ? AND scope = 'user' AND logical_path = ?", user.ID, upload.Filename).Scan(&exists)
		if err == nil {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusConflict, "asset_name_exists")
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		var count, size int64
		if err = tx.QueryRow("SELECT COUNT(*), COALESCE(SUM(size_bytes), 0) FROM assets WHERE user_id = ? AND scope = 'user'", user.ID).Scan(&count, &size); err != nil {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if !withinGlobal(count+1, size+record.SizeBytes) {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusConflict, "storage_limit")
			return
		}
		if err := tx.Commit(); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if err := storage.Write(user.ID, record.StorageKey, upload.Bytes); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		now := time.Now().Unix()
		if _, err := db.Exec("INSERT INTO assets (id, user_id, scope, project_id, logical_path, media_type, size_bytes, sha256, storage_key, created_at, updated_at) VALUES (?, ?, 'user', NULL, ?, ?, ?, ?, ?, ?, ?)", record.ID, user.ID, upload.Filename, upload.MediaType, record.SizeBytes, record.SHA256, record.StorageKey, now, now); err != nil {
			_ = storage.Remove(user.ID, record.StorageKey)
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusCreated, AssetSummary{ID: record.ID, Path: upload.Filename, MediaType: upload.MediaType, SizeBytes: record.SizeBytes, SHA256: record.SHA256})
	}
}

func deleteAssetHandler(db *sql.DB, storage *AssetStorage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		id, ok := assetID(r)
		if !ok {
			errorutil.WriteError(w, http.StatusNotFound, "not_found")
			return
		}
		var storageKey string
		err := db.QueryRow("SELECT storage_key FROM assets WHERE id = ? AND user_id = ? AND scope = 'user'", id, user.ID).Scan(&storageKey)
		if errors.Is(err, sql.ErrNoRows) {
			errorutil.WriteError(w, http.StatusNotFound, "not_found")
			return
		}
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if _, err := db.Exec("DELETE FROM assets WHERE id = ? AND user_id = ? AND scope = 'user'", id, user.ID); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		_ = storage.Remove(user.ID, storageKey)
		w.WriteHeader(http.StatusNoContent)
	}
}

func assetContentHandler(db *sql.DB, storage *AssetStorage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		id, ok := assetID(r)
		if !ok {
			errorutil.WriteError(w, http.StatusNotFound, "not_found")
			return
		}
		var mediaType, storageKey string
		err := db.QueryRow("SELECT media_type, storage_key FROM assets WHERE id = ? AND user_id = ? AND scope = 'user'", id, user.ID).Scan(&mediaType, &storageKey)
		if errors.Is(err, sql.ErrNoRows) {
			errorutil.WriteError(w, http.StatusNotFound, "not_found")
			return
		}
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		content, err := storage.Read(user.ID, storageKey)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if mediaType == "" {
			mediaType = DEFAULT_MEDIA_TYPE
		}
		w.Header().Set("Content-Type", mediaType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, no-store")
		_, _ = w.Write(content)
	}
}
