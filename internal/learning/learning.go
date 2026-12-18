// Package learning owns the validated embedded lesson catalog and the
// authenticated lesson session surface: catalog/detail responses and lesson
// session start and destructive reset for the linked read-only project.
package learning

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	tutor "tutor-server"
	"tutor-server/internal/assets"
	"tutor-server/internal/auth"
	"tutor-server/internal/errorutil"
	"tutor-server/internal/project_context"
	"tutor-server/internal/users"
)

// LearningStep is one ordered step of a lesson's Learning Path.
type LearningStep struct {
	Title       string `json:"title"`
	Explanation string `json:"explanation"`
	Task        string `json:"task"`
	Checkpoint  string `json:"checkpoint"`
	Hint        string `json:"hint"`
}

// LessonDefinition is the fully parsed, validated content of one lesson. The
// private teaching fields stay server-side and are never serialized.
type LessonDefinition struct {
	ID                 string
	Version            int64
	Title              string
	Goals              []string
	Concepts           []string
	LearningPath       []LearningStep
	StarterCode        string
	CompletionCriteria []string
	TutorGuidance      string
	RawMarkdown        string
	Definitions        map[string]LessonDefinition
}

// LessonCatalog is the validated embedded lesson set sorted by ID.
type LessonCatalog struct {
	Lessons []LessonDefinition
}

func (c *LessonCatalog) get(id string) *LessonDefinition {
	for i := range c.Lessons {
		if c.Lessons[i].ID == id {
			return &c.Lessons[i]
		}
	}
	return nil
}

// LoadEmbeddedCatalog walks the embedded lessons tree, validates each lesson
// directory and ID, and returns the catalog sorted by directory name.
func LoadEmbeddedCatalog() (*LessonCatalog, error) {
	return loadCatalog(tutor.LessonsFS)
}

func loadCatalog(fsys fs.FS) (*LessonCatalog, error) {
	root := "lessons"
	entries, err := fs.ReadDir(fsys, root)
	if err != nil {
		root = "server/lessons"
		entries, err = fs.ReadDir(fsys, root)
	}
	if err != nil {
		return nil, err
	}
	type lessonSource struct {
		name  string
		files map[string]string
	}
	var sources []lessonSource
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		files, err := fs.ReadDir(fsys, root+"/"+name)
		if err != nil {
			return nil, err
		}
		definitions := make(map[string]string)
		for _, file := range files {
			if file.IsDir() {
				return nil, fmt.Errorf("lesson directory %s has unexpected file %s", name, file.Name())
			}
			fileName := file.Name()
			if fileName != "lesson.en.md" && (strings.HasPrefix(fileName, "lesson.") && strings.HasSuffix(fileName, ".md")) {
				code := strings.TrimSuffix(strings.TrimPrefix(fileName, "lesson."), ".md")
				if _, ok := users.LanguageFromCode(code); !ok {
					return nil, fmt.Errorf("lesson directory %s has unexpected lesson definition %s", name, fileName)
				}
			}
			if fileName != "lesson.en.md" && !(strings.HasPrefix(fileName, "lesson.") && strings.HasSuffix(fileName, ".md")) {
				return nil, fmt.Errorf("lesson directory %s has unexpected file %s", name, fileName)
			}
			content, err := fs.ReadFile(fsys, root+"/"+name+"/"+fileName)
			if err != nil {
				return nil, err
			}
			code := strings.TrimSuffix(strings.TrimPrefix(fileName, "lesson."), ".md")
			definitions[code] = string(content)
		}
		if _, ok := definitions["en"]; !ok {
			return nil, fmt.Errorf("lesson directory %s is missing lesson.en.md", name)
		}
		sources = append(sources, lessonSource{name: name, files: definitions})
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].name < sources[j].name })
	if len(sources) == 0 {
		return nil, fmt.Errorf("lesson catalog directory %s contains no lesson directories", root)
	}
	catalog := &LessonCatalog{}
	seen := make(map[string]bool)
	for _, source := range sources {
		if !validID(source.name) {
			return nil, fmt.Errorf("lesson ID is invalid: %s", source.name)
		}
		if seen[source.name] {
			return nil, fmt.Errorf("lesson ID is duplicated: %s", source.name)
		}
		seen[source.name] = true
		defs := make(map[string]LessonDefinition)
		for code, content := range source.files {
			def, err := ParseLesson(source.name, content)
			if err != nil {
				return nil, err
			}
			defs[code] = def
		}
		def := defs["en"]
		def.Definitions = defs
		catalog.Lessons = append(catalog.Lessons, def)
	}
	return catalog, nil
}

func selectDefinition(defs map[string]LessonDefinition, locale string) LessonDefinition {
	if def, ok := defs[locale]; ok {
		return def
	}
	return defs["en"]
}

func (c *LessonCatalog) definitionsFor(id string) map[string]LessonDefinition {
	def := c.get(id)
	if def == nil {
		return nil
	}
	return def.Definitions
}

// validID reports whether id is a non-empty ASCII lowercase letter/digit/'-'
// string with no leading, trailing, or consecutive hyphens.
func validID(id string) bool {
	if id == "" || id[0] == '-' {
		return false
	}
	previousHyphen := false
	for i := 0; i < len(id); i++ {
		b := id[i]
		if b == '-' {
			if previousHyphen {
				return false
			}
			previousHyphen = true
		} else if (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') {
			previousHyphen = false
		} else {
			return false
		}
	}
	return !previousHyphen
}

// ParseLesson parses and validates one lesson Markdown source into a
// LessonDefinition with version 1 and the raw source preserved.
func ParseLesson(id, source string) (LessonDefinition, error) {
	lines := strings.Split(source, "\n")
	titleIndex := -1
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			titleIndex = i
			break
		}
	}
	if titleIndex == -1 {
		return LessonDefinition{}, errors.New("the first nonblank line must be an H1 title")
	}
	titleLine := lines[titleIndex]
	title, ok := strings.CutPrefix(titleLine, "# ")
	if !ok {
		return LessonDefinition{}, errors.New("the first nonblank line must be one nonblank '# ' title")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return LessonDefinition{}, errors.New("the first nonblank line must be one nonblank '# ' title")
	}

	var sectionNames = [...]string{"Goals", "Concepts", "Learning Path", "Starter Code", "Completion Criteria", "Tutor Guidance"}
	type header struct {
		index int
		name  string
	}
	var headers []header
	inCode := false
	for i := titleIndex + 1; i < len(lines); i++ {
		line := lines[i]
		if line == "```python" && !inCode {
			inCode = true
			continue
		}
		if line == "```" && inCode {
			inCode = false
			continue
		}
		if inCode {
			continue
		}
		if strings.HasPrefix(line, "##") && !strings.HasPrefix(line, "###") {
			name, ok := strings.CutPrefix(line, "## ")
			if !ok {
				return LessonDefinition{}, errors.New("H2 headings must use an exact section name")
			}
			if !containsString(sectionNames[:], name) {
				return LessonDefinition{}, fmt.Errorf("unknown H2 section: %s", name)
			}
			headers = append(headers, header{index: i, name: name})
		} else if strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "### ") && strings.TrimSpace(line) != "" {
			return LessonDefinition{}, errors.New("unexpected heading")
		}
	}

	if len(headers) != len(sectionNames) {
		expected := "no additional section"
		if len(headers) < len(sectionNames) {
			expected = sectionNames[len(headers)]
		}
		return LessonDefinition{}, fmt.Errorf("missing H2 section: %s", expected)
	}
	for position, h := range headers {
		if h.name != sectionNames[position] {
			if containsString(sectionNames[:position], h.name) {
				return LessonDefinition{}, fmt.Errorf("duplicate H2 section: %s", h.name)
			}
			return LessonDefinition{}, fmt.Errorf("H2 section %s is out of order; expected %s", h.name, sectionNames[position])
		}
	}
	for i := titleIndex + 1; i < headers[0].index; i++ {
		if strings.TrimSpace(lines[i]) != "" {
			return LessonDefinition{}, errors.New("nonblank material appears before Goals")
		}
	}

	section := func(position int) []string {
		start := headers[position].index + 1
		end := len(lines)
		if position+1 < len(headers) {
			end = headers[position+1].index
		}
		return lines[start:end]
	}
	goals, err := parseList("Goals", section(0))
	if err != nil {
		return LessonDefinition{}, err
	}
	concepts, err := parseList("Concepts", section(1))
	if err != nil {
		return LessonDefinition{}, err
	}
	learningPath, err := parseLearningPath(section(2))
	if err != nil {
		return LessonDefinition{}, err
	}
	starterCode, err := parseStarterCode(section(3))
	if err != nil {
		return LessonDefinition{}, err
	}
	completionCriteria, err := parseList("Completion Criteria", section(4))
	if err != nil {
		return LessonDefinition{}, err
	}
	tutorGuidance, err := parseTutorGuidance(section(5))
	if err != nil {
		return LessonDefinition{}, err
	}

	return LessonDefinition{
		ID:                 id,
		Version:            1,
		Title:              title,
		Goals:              goals,
		Concepts:           concepts,
		LearningPath:       learningPath,
		StarterCode:        starterCode,
		CompletionCriteria: completionCriteria,
		TutorGuidance:      tutorGuidance,
		RawMarkdown:        source,
	}, nil
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func trimmedBounds(lines []string) (int, int, bool) {
	start := -1
	end := -1
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			if start == -1 {
				start = i
			}
			end = i
		}
	}
	if start == -1 {
		return 0, 0, false
	}
	return start, end, true
}

func parseList(section string, lines []string) ([]string, error) {
	start, end, ok := trimmedBounds(lines)
	if !ok {
		return nil, fmt.Errorf("%s must contain one or more nonblank '- ' items", section)
	}
	var items []string
	for i := start; i <= end; i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			continue
		}
		item, ok := strings.CutPrefix(line, "- ")
		if !ok {
			return nil, errors.New("every nonblank line must be a '- ' item")
		}
		item = strings.TrimSpace(item)
		if item == "" {
			return nil, errors.New("list items must be nonblank")
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%s must contain one or more nonblank '- ' items", section)
	}
	return items, nil
}

func parseLearningPath(lines []string) ([]LearningStep, error) {
	type stepStart struct {
		index int
		title string
	}
	var starts []stepStart
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if title, ok := strings.CutPrefix(line, "### "); ok {
			title = strings.TrimSpace(title)
			if title == "" {
				return nil, errors.New("step titles must be nonblank")
			}
			starts = append(starts, stepStart{index: i, title: title})
		} else if len(starts) == 0 {
			return nil, errors.New("every nonblank line must start a step with '### '")
		}
	}
	if len(starts) == 0 {
		return nil, errors.New("must contain one or more steps")
	}
	var steps []LearningStep
	for position, start := range starts {
		end := len(lines)
		if position+1 < len(starts) {
			end = starts[position+1].index
		}
		fields, err := parseStepFields(start.title, lines[start.index+1:end])
		if err != nil {
			return nil, err
		}
		steps = append(steps, LearningStep{
			Title:       start.title,
			Explanation: fields[0],
			Task:        fields[1],
			Checkpoint:  fields[2],
			Hint:        fields[3],
		})
	}
	return steps, nil
}

func parseStepFields(title string, lines []string) ([4]string, error) {
	var fields = [...]string{"**Explanation:**", "**Task:**", "**Checkpoint:**", "**Hint:**"}
	var values []string
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(values) >= len(fields) {
			return [4]string{}, fmt.Errorf("Learning Path step '%s' contains an extra field", title)
		}
		label := fields[len(values)]
		value, ok := strings.CutPrefix(line, label)
		if !ok {
			return [4]string{}, fmt.Errorf("Learning Path step '%s' expected %s", title, label)
		}
		value = strings.TrimSpace(value)
		if value == "" {
			return [4]string{}, fmt.Errorf("Learning Path step '%s' %s value must be nonblank", title, label)
		}
		values = append(values, value)
	}
	if len(values) != len(fields) {
		return [4]string{}, fmt.Errorf("Learning Path step '%s' missing %s", title, fields[len(values)])
	}
	return [4]string{values[0], values[1], values[2], values[3]}, nil
}

func parseStarterCode(lines []string) (string, error) {
	start, end, ok := trimmedBounds(lines)
	if !ok {
		return "", errors.New("must contain exactly one ```python block")
	}
	if lines[start] != "```python" {
		return "", errors.New("must start with exactly one ```python fence")
	}
	if start == end {
		return "", errors.New("is missing its closing ``` fence")
	}
	closeIndex := -1
	for i := start + 1; i <= end; i++ {
		if lines[i] == "```" {
			closeIndex = i
			break
		}
	}
	if closeIndex == -1 {
		return "", errors.New("is missing its closing ``` fence")
	}
	for i := closeIndex + 1; i <= end; i++ {
		if strings.TrimSpace(lines[i]) != "" {
			return "", errors.New("contains nonblank material outside the code fence")
		}
	}
	code := strings.Join(lines[start+1:closeIndex], "\n")
	if code != "" {
		code = strings.TrimRight(code, "\n")
		code += "\n"
	}
	return code, nil
}

func parseTutorGuidance(lines []string) (string, error) {
	start, end, ok := trimmedBounds(lines)
	if !ok {
		return "", errors.New("must be trimmed nonempty text")
	}
	guidance := strings.TrimSpace(strings.Join(lines[start:end+1], "\n"))
	if guidance == "" {
		return "", errors.New("must be trimmed nonempty text")
	}
	return guidance, nil
}

// RawMarkdownForProject returns the fixed English lesson Markdown for an
// owner-validated linked project, or "" when the project has no lesson.
func RawMarkdownForProject(db *sql.DB, userID, projectID int64, catalog *LessonCatalog) (string, error) {
	var lessonID string
	err := db.QueryRow("SELECT lesson_id FROM lesson_sessions WHERE project_id = ? AND user_id = ?", projectID, userID).Scan(&lessonID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defs := catalog.definitionsFor(lessonID)
	if defs == nil {
		return "", nil
	}
	return selectDefinition(defs, "en").RawMarkdown, nil
}

// LessonForProject returns the lesson definition for an owner-validated linked
// project, or nil when the project has no lesson.
func LessonForProject(db *sql.DB, userID, projectID int64, catalog *LessonCatalog) (*LessonDefinition, error) {
	var lessonID string
	err := db.QueryRow("SELECT lesson_id FROM lesson_sessions WHERE project_id = ? AND user_id = ?", projectID, userID).Scan(&lessonID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defs := catalog.definitionsFor(lessonID)
	if defs == nil {
		return nil, nil
	}
	def := selectDefinition(defs, "en")
	return &def, nil
}

// CompleteSession marks an owner-validated lesson session completed with the
// tutor's verdict summary, never overwriting an earlier completion time.
type executor interface {
	Exec(string, ...any) (sql.Result, error)
}

func CompleteSession(db executor, userID, projectID int64, summary string) (bool, error) {
	now := time.Now().Unix()
	result, err := db.Exec(
		"UPDATE lesson_sessions SET status = 'completed', progress_summary = ?, updated_at = ?, completed_at = COALESCE(completed_at, ?) WHERE project_id = ? AND user_id = ? AND status <> 'completed'",
		summary, now, now, projectID, userID,
	)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed == 1, nil
}

// LessonMessage is one stored lesson chat message.
type LessonMessage struct {
	ID             int64   `json:"id"`
	Sequence       int64   `json:"sequence"`
	Role           string  `json:"role"`
	Content        string  `json:"content"`
	CodeSnapshot   string  `json:"code_snapshot"`
	OutputSnapshot *string `json:"output_snapshot"`
	CreatedAt      int64   `json:"created_at"`
}

// LessonListItem is the browser list projection of one lesson.
type LessonListItem struct {
	ID              string         `json:"id"`
	Version         int64          `json:"version"`
	Title           string         `json:"title"`
	Goals           []string       `json:"goals"`
	Concepts        []string       `json:"concepts"`
	LearningPath    []LearningStep `json:"learning_path"`
	Status          string         `json:"status"`
	SessionID       *int64         `json:"session_id"`
	ProjectID       *int64         `json:"project_id"`
	CurrentStep     string         `json:"current_step"`
	ProgressSummary string         `json:"progress_summary"`
	StartedAt       *int64         `json:"started_at"`
	UpdatedAt       *int64         `json:"updated_at"`
	CompletedAt     *int64         `json:"completed_at"`
}

// LessonDetail embeds LessonListItem and adds the session messages; the
// embedded fields serialize flat.
type LessonDetail struct {
	LessonListItem
	Messages []LessonMessage `json:"messages"`
}

// Status maps a stored session status to its browser projection.
func Status(s string) string {
	switch s {
	case "completed":
		return "completed"
	case "in_progress":
		return "in_progress"
	default:
		return "not_started"
	}
}

// sessionRow is one owner-scoped lesson session row.
type sessionRow struct {
	ID              int64
	ProjectID       int64
	Status          string
	ProgressSummary string
	CurrentStep     string
	StartedAt       int64
	UpdatedAt       int64
	CompletedAt     *int64
}

// queryer abstracts *sql.DB and *sql.Tx for owner-scoped lesson queries.
type queryer interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}

// SessionRow loads the owner-scoped lesson session, or nil when absent.
func SessionRow(db queryer, userID int64, lessonID string) (*sessionRow, error) {
	var row sessionRow
	err := db.QueryRow(
		"SELECT id, project_id, status, progress_summary, current_step, started_at, updated_at, completed_at FROM lesson_sessions WHERE user_id = ? AND lesson_id = ?",
		userID, lessonID,
	).Scan(&row.ID, &row.ProjectID, &row.Status, &row.ProgressSummary, &row.CurrentStep, &row.StartedAt, &row.UpdatedAt, &row.CompletedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Detail builds the complete lesson detail for an owner-scoped session.
func Detail(db queryer, userID int64, lessonID string, catalog *LessonCatalog) (LessonDetail, error) {
	return detail(db, userID, lessonID, catalog, "en")
}

func detail(db queryer, userID int64, lessonID string, catalog *LessonCatalog, locale string) (LessonDetail, error) {
	def := catalog.get(lessonID)
	if def == nil {
		return LessonDetail{}, errors.New("lesson_not_found")
	}
	session, err := SessionRow(db, userID, lessonID)
	if err != nil {
		return LessonDetail{}, err
	}
	selected := selectDefinition(catalog.definitionsFor(lessonID), locale)
	detail := LessonDetail{
		LessonListItem: LessonListItem{
			ID:           selected.ID,
			Version:      selected.Version,
			Title:        selected.Title,
			Goals:        selected.Goals,
			Concepts:     selected.Concepts,
			LearningPath: selected.LearningPath,
		},
	}
	detail.Messages = make([]LessonMessage, 0)
	if session == nil {
		detail.Status = "not_started"
		return detail, nil
	}
	detail.Status = Status(session.Status)
	detail.SessionID = &session.ID
	detail.ProjectID = &session.ProjectID
	detail.CurrentStep = session.CurrentStep
	detail.ProgressSummary = session.ProgressSummary
	detail.StartedAt = &session.StartedAt
	detail.UpdatedAt = &session.UpdatedAt
	detail.CompletedAt = session.CompletedAt
	rows, err := db.Query(
		"SELECT lesson_messages.id, lesson_messages.sequence, lesson_messages.role, lesson_messages.content, lesson_messages.code_snapshot, lesson_messages.output_snapshot, lesson_messages.created_at FROM lesson_messages JOIN lesson_sessions ON lesson_sessions.id = lesson_messages.session_id WHERE lesson_messages.session_id = ? AND lesson_sessions.user_id = ? ORDER BY lesson_messages.sequence",
		session.ID, userID,
	)
	if err != nil {
		return LessonDetail{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var msg LessonMessage
		if err := rows.Scan(&msg.ID, &msg.Sequence, &msg.Role, &msg.Content, &msg.CodeSnapshot, &msg.OutputSnapshot, &msg.CreatedAt); err != nil {
			return LessonDetail{}, err
		}
		detail.Messages = append(detail.Messages, msg)
	}
	if err := rows.Err(); err != nil {
		return LessonDetail{}, err
	}
	return detail, nil
}

// CreateSession inserts a lesson-linked project, its main.py file, empty chat
// context, and an in-progress lesson session in the caller's transaction.
func CreateSession(tx *sql.Tx, userID int64, def LessonDefinition, goals string, now int64, ids *[2]int64) (int64, error) {
	var projectID int64
	if ids != nil {
		projectID = ids[0]
		if _, err := tx.Exec("INSERT INTO projects (id, user_id, name, goals, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)", projectID, userID, def.Title, goals, now, now); err != nil {
			return 0, err
		}
	} else {
		result, err := tx.Exec("INSERT INTO projects (user_id, name, goals, created_at, updated_at) VALUES (?, ?, ?, ?, ?)", userID, def.Title, goals, now, now)
		if err != nil {
			return 0, err
		}
		projectID, err = result.LastInsertId()
		if err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec("INSERT INTO project_files (project_id, path, content, updated_at) VALUES (?, 'main.py', ?, ?)", projectID, def.StarterCode, now); err != nil {
		return 0, err
	}
	if err := project_context.Create(tx, projectID); err != nil {
		return 0, err
	}
	var sessionID int64
	if ids != nil {
		sessionID = ids[1]
		if _, err := tx.Exec("INSERT INTO lesson_sessions (id, user_id, lesson_id, lesson_version, project_id, status, started_at, updated_at) VALUES (?, ?, ?, ?, ?, 'in_progress', ?, ?)", sessionID, userID, def.ID, def.Version, projectID, now, now); err != nil {
			return 0, err
		}
	} else {
		result, err := tx.Exec("INSERT INTO lesson_sessions (user_id, lesson_id, lesson_version, project_id, status, started_at, updated_at) VALUES (?, ?, ?, ?, 'in_progress', ?, ?)", userID, def.ID, def.Version, projectID, now, now)
		if err != nil {
			return 0, err
		}
		sessionID, err = result.LastInsertId()
		if err != nil {
			return 0, err
		}
	}
	return sessionID, nil
}

// Runtime is the narrow application surface the learning handlers consume.
// It intentionally does not import internal/state.
type Runtime interface {
	Database() *sql.DB
	CookieSecure() bool
	LessonCatalog() *LessonCatalog
	Assets() *assets.AssetStorage
}

func requireAuth(runtime Runtime, w http.ResponseWriter, r *http.Request) (*auth.AuthenticatedUser, bool) {
	user, err := auth.Authenticate(runtime.Database(), r)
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

func listHandler(runtime Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(runtime, w, r)
		if !ok {
			return
		}
		catalog := runtime.LessonCatalog()
		items := make([]LessonListItem, 0, len(catalog.Lessons))
		for i := range catalog.Lessons {
			def := &catalog.Lessons[i]
			selected := selectDefinition(catalog.definitionsFor(def.ID), user.Language)
			session, err := SessionRow(runtime.Database(), user.ID, def.ID)
			if err != nil {
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			item := LessonListItem{
				ID:           def.ID,
				Version:      def.Version,
				Title:        selected.Title,
				Goals:        selected.Goals,
				Concepts:     selected.Concepts,
				LearningPath: selected.LearningPath,
			}
			if session != nil {
				item.Status = Status(session.Status)
				item.SessionID = &session.ID
				item.ProjectID = &session.ProjectID
				item.CurrentStep = session.CurrentStep
				item.ProgressSummary = session.ProgressSummary
				item.StartedAt = &session.StartedAt
				item.UpdatedAt = &session.UpdatedAt
				item.CompletedAt = session.CompletedAt
			} else {
				item.Status = "not_started"
			}
			items = append(items, item)
		}
		errorutil.WriteJSON(w, http.StatusOK, items)
	}
}

func getHandler(runtime Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(runtime, w, r)
		if !ok {
			return
		}
		detail, err := detail(runtime.Database(), user.ID, r.PathValue("id"), runtime.LessonCatalog(), user.Language)
		if err != nil {
			if err.Error() == "lesson_not_found" {
				errorutil.WriteError(w, http.StatusNotFound, "lesson_not_found")
			} else {
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			}
			return
		}
		errorutil.WriteJSON(w, http.StatusOK, detail)
	}
}

func startHandler(runtime Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(runtime, w, r)
		if !ok {
			return
		}
		lessonID := r.PathValue("id")
		catalog := runtime.LessonCatalog()
		def := catalog.get(lessonID)
		if def == nil {
			errorutil.WriteError(w, http.StatusNotFound, "lesson_not_found")
			return
		}
		db := runtime.Database()
		tx, err := db.Begin()
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		session, err := SessionRow(tx, user.ID, lessonID)
		if err != nil {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if session != nil {
			detail, err := detail(tx, user.ID, lessonID, catalog, user.Language)
			if err != nil {
				tx.Rollback()
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			if err := tx.Commit(); err != nil {
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			errorutil.WriteJSON(w, http.StatusOK, detail)
			return
		}
		if err := tx.Commit(); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		selected := selectDefinition(catalog.definitionsFor(lessonID), user.Language)
		goals := strings.Join(selected.Goals, "\n")
		tx, err = db.Begin()
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		session, err = SessionRow(tx, user.ID, lessonID)
		if err != nil {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if session != nil {
			detail, err := detail(tx, user.ID, lessonID, catalog, user.Language)
			if err != nil {
				tx.Rollback()
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			if err := tx.Commit(); err != nil {
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			errorutil.WriteJSON(w, http.StatusOK, detail)
			return
		}
		now := time.Now().Unix()
		if _, err := CreateSession(tx, user.ID, selected, goals, now, nil); err != nil {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		detail, err := detail(tx, user.ID, lessonID, catalog, user.Language)
		if err != nil {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if err := tx.Commit(); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		errorutil.WriteJSON(w, http.StatusCreated, detail)
	}
}

func resetHandler(runtime Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(runtime, w, r)
		if !ok {
			return
		}
		lessonID := r.PathValue("id")
		catalog := runtime.LessonCatalog()
		def := catalog.get(lessonID)
		if def == nil {
			errorutil.WriteError(w, http.StatusNotFound, "lesson_not_found")
			return
		}
		db := runtime.Database()
		selected := selectDefinition(catalog.definitionsFor(lessonID), user.Language)
		goals := strings.Join(selected.Goals, "\n")
		now := time.Now().Unix()
		tx, err := db.Begin()
		if err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		old, err := SessionRow(tx, user.ID, lessonID)
		if err != nil {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		var replacementIDs *[2]int64
		var oldStorageKeys []string
		if old != nil {
			var projectID, sessionID int64
			if err := tx.QueryRow("SELECT COALESCE(MAX(id), 0) + 1 FROM projects").Scan(&projectID); err != nil {
				tx.Rollback()
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			if err := tx.QueryRow("SELECT COALESCE(MAX(id), 0) + 1 FROM lesson_sessions").Scan(&sessionID); err != nil {
				tx.Rollback()
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			replacementIDs = &[2]int64{projectID, sessionID}
			rows, err := tx.Query("SELECT storage_key FROM assets WHERE project_id = ? AND user_id = ? AND scope = 'project'", old.ProjectID, user.ID)
			if err != nil {
				tx.Rollback()
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			for rows.Next() {
				var key string
				if err := rows.Scan(&key); err != nil {
					rows.Close()
					tx.Rollback()
					errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
					return
				}
				oldStorageKeys = append(oldStorageKeys, key)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				tx.Rollback()
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			if _, err := tx.Exec("DELETE FROM lesson_sessions WHERE id = ? AND user_id = ?", old.ID, user.ID); err != nil {
				tx.Rollback()
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			if _, err := tx.Exec("DELETE FROM projects WHERE id = ? AND user_id = ?", old.ProjectID, user.ID); err != nil {
				tx.Rollback()
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
		}
		if _, err := CreateSession(tx, user.ID, selected, goals, now, replacementIDs); err != nil {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		detail, err := detail(tx, user.ID, lessonID, catalog, user.Language)
		if err != nil {
			tx.Rollback()
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if err := tx.Commit(); err != nil {
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		for _, key := range oldStorageKeys {
			if err := runtime.Assets().Remove(user.ID, key); err != nil {
				log.Printf("asset orphan cleanup failed after lesson reset for project %v", replacementIDs)
			}
		}
		errorutil.WriteJSON(w, http.StatusCreated, detail)
	}
}

// Register mounts the authenticated lesson routes on mux.
func Register(mux *http.ServeMux, runtime Runtime) {
	mux.HandleFunc("GET /api/lessons", listHandler(runtime))
	mux.HandleFunc("GET /api/lessons/{id}", getHandler(runtime))
	mux.HandleFunc("POST /api/lessons/{id}/start", startHandler(runtime))
	mux.HandleFunc("POST /api/lessons/{id}/reset", resetHandler(runtime))
}
