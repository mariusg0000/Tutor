package learning

import (
	"database/sql"
	"strings"
	"testing"
	"testing/fstest"

	_ "modernc.org/sqlite"
)

const validLessonSource = "# Title\n\n## Goals\n- Goal\n\n## Concepts\n- Concept\n\n## Learning Path\n### Step\n**Explanation:** Explanation\n**Task:** Task\n**Checkpoint:** Checkpoint\n**Hint:** Hint\n\n## Starter Code\n```python\ncode\n```\n\n## Completion Criteria\n- Criterion\n\n## Tutor Guidance\nGuidance\n"

func TestParseLessonValid(t *testing.T) {
	def, err := ParseLesson("lesson", validLessonSource)
	if err != nil {
		t.Fatalf("ParseLesson returned error: %v", err)
	}
	if def.Version != 1 {
		t.Errorf("version = %d, want 1", def.Version)
	}
	if def.StarterCode != "code\n" {
		t.Errorf("starter_code = %q, want %q", def.StarterCode, "code\n")
	}
}

func TestParseLessonRejects(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{"missing Tutor Guidance", strings.Replace(validLessonSource, "\n## Tutor Guidance\nGuidance", "", 1)},
		{"reordered Goals/Concepts", strings.Replace(validLessonSource, "## Goals", "## Concepts", 1)},
		{"unknown section", strings.Replace(validLessonSource, "## Goals", "## Unknown", 1)},
		{"duplicate section", strings.Replace(validLessonSource, "## Tutor Guidance", "## Goals\n- duplicate\n\n## Tutor Guidance", 1)},
		{"non-list goal", strings.Replace(validLessonSource, "- Goal", "not a list", 1)},
		{"unclosed fence", strings.Replace(validLessonSource, "```python\ncode\n```", "```python\ncode", 1)},
		{"trailing material after fence", strings.Replace(validLessonSource, "```python\ncode\n```", "```python\ncode\n```\nextra", 1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseLesson("lesson", tc.source); err == nil {
				t.Errorf("ParseLesson(%q) expected error, got nil", tc.name)
			}
		})
	}

	empty := strings.Replace(validLessonSource, "```python\ncode\n```", "```python\n```", 1)
	def, err := ParseLesson("lesson", empty)
	if err != nil {
		t.Fatalf("ParseLesson with empty starter code returned error: %v", err)
	}
	if def.StarterCode != "" {
		t.Errorf("starter_code = %q, want empty", def.StarterCode)
	}
}

func TestLoadCatalogRequiresEnglish(t *testing.T) {
	_, err := loadCatalog(fstest.MapFS{"lessons/a/lesson.ro.md": &fstest.MapFile{Data: []byte(validLessonSource)}})
	if err == nil {
		t.Fatal("loadCatalog expected missing English definition error")
	}
}

func TestLoadCatalogRejectsUnknownLocaleFile(t *testing.T) {
	_, err := loadCatalog(fstest.MapFS{
		"lessons/a/lesson.en.md": &fstest.MapFile{Data: []byte(validLessonSource)},
		"lessons/a/lesson.xx.md": &fstest.MapFile{Data: []byte(validLessonSource)},
	})
	if err == nil {
		t.Fatal("loadCatalog expected unknown locale error")
	}
}

func TestLoadCatalogLoadsOptionalLocale(t *testing.T) {
	romanian := strings.Replace(validLessonSource, "# Title", "# Titlu românesc", 1)
	catalog, err := loadCatalog(fstest.MapFS{
		"lessons/a/lesson.en.md": &fstest.MapFile{Data: []byte(validLessonSource)},
		"lessons/a/lesson.ro.md": &fstest.MapFile{Data: []byte(romanian)},
	})
	if err != nil {
		t.Fatalf("loadCatalog returned error: %v", err)
	}
	defs := catalog.definitionsFor("a")
	if got := selectDefinition(defs, "ro").Title; got != "Titlu românesc" {
		t.Errorf("Romanian title = %q, want %q", got, "Titlu românesc")
	}
	if got := selectDefinition(defs, "de").Title; got != "Title" {
		t.Errorf("fallback title = %q, want %q", got, "Title")
	}
}

func TestCompleteSessionReturnsChangedOnlyForFirstCompletion(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open returned error: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE lesson_sessions (
		project_id INTEGER,
		user_id INTEGER,
		status TEXT,
		progress_summary TEXT,
		updated_at INTEGER,
		completed_at INTEGER
	)`); err != nil {
		t.Fatalf("create table returned error: %v", err)
	}
	if _, err := db.Exec("INSERT INTO lesson_sessions (project_id, user_id, status) VALUES (?, ?, 'in_progress')", 7, 11); err != nil {
		t.Fatalf("insert session returned error: %v", err)
	}

	changed, err := CompleteSession(db, 11, 7, "first summary")
	if err != nil || !changed {
		t.Fatalf("first CompleteSession = (%v, %v), want (true, nil)", changed, err)
	}
	var firstCompletedAt sql.NullInt64
	if err := db.QueryRow("SELECT completed_at FROM lesson_sessions WHERE project_id = ? AND user_id = ?", 7, 11).Scan(&firstCompletedAt); err != nil {
		t.Fatalf("query first completion returned error: %v", err)
	}
	if !firstCompletedAt.Valid {
		t.Fatal("first completed_at is null")
	}

	changed, err = CompleteSession(db, 11, 7, "different summary")
	if err != nil || changed {
		t.Fatalf("second CompleteSession = (%v, %v), want (false, nil)", changed, err)
	}
	var status, summary string
	var secondCompletedAt sql.NullInt64
	if err := db.QueryRow("SELECT status, progress_summary, completed_at FROM lesson_sessions WHERE project_id = ? AND user_id = ?", 7, 11).Scan(&status, &summary, &secondCompletedAt); err != nil {
		t.Fatalf("query second completion returned error: %v", err)
	}
	if status != "completed" {
		t.Errorf("status = %q, want completed", status)
	}
	if !secondCompletedAt.Valid || secondCompletedAt.Int64 != firstCompletedAt.Int64 {
		t.Errorf("completed_at = %v, want unchanged %v", secondCompletedAt, firstCompletedAt)
	}
	if summary != "first summary" {
		t.Errorf("progress_summary = %q, want first summary", summary)
	}
}

func TestCompleteSessionSupportsCallerTransactionRollback(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open returned error: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE lesson_sessions (
		project_id INTEGER,
		user_id INTEGER,
		status TEXT,
		progress_summary TEXT,
		updated_at INTEGER,
		completed_at INTEGER
	)`); err != nil {
		t.Fatalf("create table returned error: %v", err)
	}
	if _, err := db.Exec("INSERT INTO lesson_sessions (project_id, user_id, status) VALUES (?, ?, 'in_progress')", 7, 11); err != nil {
		t.Fatalf("insert session returned error: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("Begin returned error: %v", err)
	}
	changed, err := CompleteSession(tx, 11, 7, "rolled back summary")
	if err != nil || !changed {
		t.Fatalf("CompleteSession = (%v, %v), want (true, nil)", changed, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback returned error: %v", err)
	}

	var status string
	var summary, completedAt sql.NullString
	if err := db.QueryRow("SELECT status, progress_summary, completed_at FROM lesson_sessions WHERE project_id = ? AND user_id = ?", 7, 11).Scan(&status, &summary, &completedAt); err != nil {
		t.Fatalf("query after rollback returned error: %v", err)
	}
	if status != "in_progress" {
		t.Errorf("status = %q, want in_progress", status)
	}
	if summary.Valid || completedAt.Valid {
		t.Errorf("completion fields = (%v, %v), want null", summary, completedAt)
	}
}
