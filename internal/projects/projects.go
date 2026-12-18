// Package projects persists authenticated learner projects and their single
// editable Python file. Every project operation scopes its SQL directly to the
// authenticated owner, and creation uses one transaction before the complete
// detail is returned.
package projects

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tutor-server/internal/assets"
	"tutor-server/internal/auth"
	"tutor-server/internal/errorutil"
	"tutor-server/internal/project_context"
)

// MAIN_PATH is the single editable project file path.
const MAIN_PATH = "main.py"

// ProjectSummary is the browser list projection of one project.
type ProjectSummary struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// ProjectFile is one stored project file.
type ProjectFile struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	UpdatedAt int64  `json:"updated_at"`
}

// ProjectDetail is the complete owner-scoped project projection including its
// persisted Goals, lesson-linked read-only flag, files, and restored chat
// context.
type ProjectDetail struct {
	ID            int64                                  `json:"id"`
	Name          string                                 `json:"name"`
	CreatedAt     int64                                  `json:"created_at"`
	UpdatedAt     int64                                  `json:"updated_at"`
	Goals         string                                 `json:"goals"`
	GoalsReadOnly bool                                   `json:"goals_read_only"`
	Files         []ProjectFile                          `json:"files"`
	Context       project_context.ProjectContextResponse `json:"context"`
}

// ProjectGoals is the persisted Goals text with its lesson-linked read-only
// flag.
type ProjectGoals struct {
	Goals         string `json:"goals"`
	GoalsReadOnly bool   `json:"goals_read_only"`
}

// ProjectName trims name and validates a rune count between 1 and 80.
func ProjectName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if count := utf8.RuneCountInString(name); count < 1 || count > 80 {
		return "", errors.New("invalid")
	}
	return name, nil
}

// FileContent validates content up to 200000 bytes.
func FileContent(content string) error {
	if len(content) > 200000 {
		return errors.New("invalid")
	}
	return nil
}

// queryer abstracts *sql.DB and *sql.Tx for owner-scoped project queries.
type queryer interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}

// DetailWithTx loads the owner-scoped project detail with its files and
// restored chat context.
func DetailWithTx(q queryer, userID, projectID int64) (ProjectDetail, error) {
	var detail ProjectDetail
	var readOnly int64
	err := q.QueryRow(
		"SELECT projects.id, projects.name, projects.created_at, projects.updated_at, projects.goals, EXISTS(SELECT 1 FROM lesson_sessions WHERE lesson_sessions.project_id = projects.id) FROM projects WHERE projects.id = ? AND projects.user_id = ? AND projects.archived = 0",
		projectID, userID,
	).Scan(&detail.ID, &detail.Name, &detail.CreatedAt, &detail.UpdatedAt, &detail.Goals, &readOnly)
	if errors.Is(err, sql.ErrNoRows) {
		return ProjectDetail{}, errors.New("not_found")
	}
	if err != nil {
		return ProjectDetail{}, err
	}
	detail.GoalsReadOnly = readOnly != 0
	detail.Files = make([]ProjectFile, 0)
	rows, err := q.Query("SELECT path, content, updated_at FROM project_files WHERE project_id = ? ORDER BY path", projectID)
	if err != nil {
		return ProjectDetail{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var file ProjectFile
		if err := rows.Scan(&file.Path, &file.Content, &file.UpdatedAt); err != nil {
			return ProjectDetail{}, err
		}
		detail.Files = append(detail.Files, file)
	}
	if err := rows.Err(); err != nil {
		return ProjectDetail{}, err
	}
	db, ok := q.(*sql.DB)
	if !ok {
		return ProjectDetail{}, errors.New("invalid")
	}
	context, err := project_context.Response(db, projectID)
	if err != nil {
		return ProjectDetail{}, err
	}
	detail.Context = context
	return detail, nil
}

// CreateForUser creates an owner-scoped project with its main.py file and
// empty chat context, then returns the complete detail.
func CreateForUser(db *sql.DB, userID int64, name, initialCode string) (ProjectDetail, error) {
	name, err := ProjectName(name)
	if err != nil {
		return ProjectDetail{}, err
	}
	if err := FileContent(initialCode); err != nil {
		return ProjectDetail{}, err
	}
	now := time.Now().Unix()
	tx, err := db.Begin()
	if err != nil {
		return ProjectDetail{}, err
	}
	defer tx.Rollback()
	result, err := tx.Exec(
		"INSERT INTO projects (user_id, name, created_at, updated_at) VALUES (?, ?, ?, ?)",
		userID, name, now, now,
	)
	if err != nil {
		return ProjectDetail{}, err
	}
	projectID, err := result.LastInsertId()
	if err != nil {
		return ProjectDetail{}, err
	}
	if _, err := tx.Exec(
		"INSERT INTO project_files (project_id, path, content, updated_at) VALUES (?, 'main.py', ?, ?)",
		projectID, initialCode, now,
	); err != nil {
		return ProjectDetail{}, err
	}
	if err := project_context.Create(tx, projectID); err != nil {
		return ProjectDetail{}, err
	}
	if err := tx.Commit(); err != nil {
		return ProjectDetail{}, err
	}
	return DetailWithTx(db, userID, projectID)
}

// GoalsForUser loads the persisted Goals text for an owner-scoped project.
func GoalsForUser(db *sql.DB, userID, projectID int64) (string, error) {
	var goals string
	err := db.QueryRow(
		"SELECT goals FROM projects WHERE id = ? AND user_id = ? AND archived = 0",
		projectID, userID,
	).Scan(&goals)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errors.New("not_found")
	}
	if err != nil {
		return "", err
	}
	return goals, nil
}

// Register mounts the authenticated project routes on mux.
func Register(mux *http.ServeMux, db *sql.DB, storage *assets.AssetStorage) {
	mux.HandleFunc("GET /api/projects", listProjectsHandler(db))
	mux.HandleFunc("POST /api/projects", createProjectHandler(db))
	mux.HandleFunc("GET /api/projects/{id}", getProjectHandler(db))
	mux.HandleFunc("PATCH /api/projects/{id}", patchProjectHandler(db))
	mux.HandleFunc("POST /api/projects/{id}/archive", archiveProjectHandler(db, storage))
	mux.HandleFunc("PUT /api/projects/{id}/files", putProjectFilesHandler(db))
	mux.HandleFunc("PUT /api/projects/{id}/goals", putProjectGoalsHandler(db))
}

// projectID parses the {id} path parameter as an int64, returning false when
// it is not a valid project id.
func projectID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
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

func listProjectsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		rows, err := db.Query(
			"SELECT id, name, created_at, updated_at FROM projects WHERE user_id = ? AND archived = 0 ORDER BY updated_at DESC, id DESC",
			user.ID,
		)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		defer rows.Close()
		projects := make([]ProjectSummary, 0)
		for rows.Next() {
			var summary ProjectSummary
			if err := rows.Scan(&summary.ID, &summary.Name, &summary.CreatedAt, &summary.UpdatedAt); err != nil {
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			projects = append(projects, summary)
		}
		if err := rows.Err(); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, projects)
	}
}

func createProjectHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		var request struct {
			Name string `json:"name"`
		}
		if err := errorutil.ParseJSONBody(r, &request); err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_project")
			return
		}
		detail, err := CreateForUser(db, user.ID, request.Name, "")
		if err != nil {
			writeProjectError(w, err)
			return
		}
		errorutil.WriteJSON(w, http.StatusCreated, detail)
	}
}

func getProjectHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		id, ok := projectID(r)
		if !ok {
			errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			return
		}
		detail, err := DetailWithTx(db, user.ID, id)
		if err != nil {
			writeProjectError(w, err)
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, detail)
	}
}

func patchProjectHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		id, ok := projectID(r)
		if !ok {
			errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			return
		}
		var request struct {
			Name string `json:"name"`
		}
		if err := errorutil.ParseJSONBody(r, &request); err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_project")
			return
		}
		name, err := ProjectName(request.Name)
		if err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_project")
			return
		}
		result, err := db.Exec(
			"UPDATE projects SET name = ?, updated_at = ? WHERE id = ? AND user_id = ? AND archived = 0",
			name, time.Now().Unix(), id, user.ID,
		)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		rows, err := result.RowsAffected()
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if rows != 1 {
			errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			return
		}
		detail, err := DetailWithTx(db, user.ID, id)
		if err != nil {
			writeProjectError(w, err)
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, detail)
	}
}

func archiveProjectHandler(db *sql.DB, storage *assets.AssetStorage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		id, ok := projectID(r)
		if !ok {
			errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			return
		}
		tx, err := db.Begin()
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		defer tx.Rollback()
		var storageKeys []string
		storageRows, err := tx.Query("SELECT storage_key FROM chat_tts_audio WHERE project_id = ?", id)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		for storageRows.Next() {
			var key string
			if err := storageRows.Scan(&key); err != nil {
				storageRows.Close()
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			storageKeys = append(storageKeys, key)
		}
		storageRows.Close()
		result, err := tx.Exec(
			"UPDATE projects SET archived = 1 WHERE id = ? AND user_id = ? AND archived = 0",
			id, user.ID,
		)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		affected, err := result.RowsAffected()
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if affected != 1 {
			errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			return
		}
		if _, err := tx.Exec("DELETE FROM lesson_sessions WHERE user_id = ? AND project_id = ?", user.ID, id); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if _, err := tx.Exec("DELETE FROM chat_tts_audio WHERE project_id = ?", id); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if err := tx.Commit(); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		for _, key := range storageKeys {
			_ = storage.Remove(user.ID, key)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func putProjectFilesHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		id, ok := projectID(r)
		if !ok {
			errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			return
		}
		var request struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := errorutil.ParseJSONBody(r, &request); err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_project")
			return
		}
		if request.Path != MAIN_PATH || len(request.Content) > 200000 {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_project")
			return
		}
		now := time.Now().Unix()
		tx, err := db.Begin()
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		defer tx.Rollback()
		var probe int64
		err = tx.QueryRow(
			"SELECT id FROM projects WHERE id = ? AND user_id = ? AND archived = 0",
			id, user.ID,
		).Scan(&probe)
		if errors.Is(err, sql.ErrNoRows) {
			errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			return
		}
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if _, err := tx.Exec(
			"INSERT INTO project_files (project_id, path, content, updated_at) VALUES (?, ?, ?, ?) ON CONFLICT(project_id, path) DO UPDATE SET content = excluded.content, updated_at = excluded.updated_at",
			id, MAIN_PATH, request.Content, now,
		); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if _, err := tx.Exec(
			"UPDATE projects SET updated_at = ? WHERE id = ? AND user_id = ? AND archived = 0",
			now, id, user.ID,
		); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if err := tx.Commit(); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, ProjectFile{Path: MAIN_PATH, Content: request.Content, UpdatedAt: now})
	}
}

func putProjectGoalsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(db, w, r)
		if !ok {
			return
		}
		id, ok := projectID(r)
		if !ok {
			errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			return
		}
		var request struct {
			Goals string `json:"goals"`
		}
		if err := errorutil.ParseJSONBody(r, &request); err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_project_goals")
			return
		}
		if utf8.RuneCountInString(request.Goals) > 2000 {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_project_goals")
			return
		}
		tx, err := db.Begin()
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		defer tx.Rollback()
		var probe int64
		err = tx.QueryRow(
			"SELECT id FROM projects WHERE id = ? AND user_id = ? AND archived = 0",
			id, user.ID,
		).Scan(&probe)
		if errors.Is(err, sql.ErrNoRows) {
			errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			return
		}
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		var readOnly int64
		err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM lesson_sessions WHERE project_id = ?)", id).Scan(&readOnly)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if readOnly != 0 {
			errorutil.WriteError(w, http.StatusConflict, "project_goals_read_only")
			return
		}
		if _, err := tx.Exec(
			"UPDATE projects SET goals = ?, updated_at = ? WHERE id = ? AND user_id = ? AND archived = 0",
			request.Goals, time.Now().Unix(), id, user.ID,
		); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		var stored string
		err = tx.QueryRow(
			"SELECT goals FROM projects WHERE id = ? AND user_id = ? AND archived = 0",
			id, user.ID,
		).Scan(&stored)
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if err := tx.Commit(); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, ProjectGoals{Goals: stored, GoalsReadOnly: false})
	}
}

// writeProjectError maps a project domain error to its HTTP response.
func writeProjectError(w http.ResponseWriter, err error) {
	switch err.Error() {
	case "invalid":
		errorutil.WriteError(w, http.StatusBadRequest, "invalid_project")
	case "not_found":
		errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
	default:
		errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
	}
}
