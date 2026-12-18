package cli

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tutor-server/internal/persistence"
)

// testDB returns a temporary SQLite database with the repository schema applied.
func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := persistence.Connect(filepath.Join(t.TempDir(), "test.sqlite3"))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	schema, err := os.ReadFile("../../server/schema.sql")
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatalf("apply schema: %v", err)
	}
	return db
}

func insertUser(t *testing.T, db *sql.DB, username, role string, disabled, approved bool, language string, age int64, avatar any) {
	t.Helper()
	result, err := db.Exec(
		"INSERT INTO users (username, password_hash, role, disabled, approved) VALUES (?, 'x', ?, ?, ?)",
		username, role, disabled, approved,
	)
	if err != nil {
		t.Fatalf("insert user %s: %v", username, err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("last insert id: %v", err)
	}
	if _, err := db.Exec(
		"INSERT INTO user_profiles (user_id, language, age, sex, avatar) VALUES (?, ?, ?, 'male', ?)",
		id, language, age, avatar,
	); err != nil {
		t.Fatalf("insert profile %s: %v", username, err)
	}
}

func TestParseUserList(t *testing.T) {
	command, rest, err := Parse([]string{"user", "list"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if command != "list" {
		t.Fatalf("command = %q, want %q", command, "list")
	}
	if len(rest) != 0 {
		t.Fatalf("rest = %v, want empty", rest)
	}
}

func TestParseUserListExtraArgument(t *testing.T) {
	if _, _, err := Parse([]string{"user", "list", "extra"}); err == nil {
		t.Fatal("expected error for extra argument")
	}
}

func TestParseUserCreate(t *testing.T) {
	command, rest, err := Parse([]string{"user", "create", "alice"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if command != "create" {
		t.Fatalf("command = %q, want %q", command, "create")
	}
	if len(rest) != 1 || rest[0] != "alice" {
		t.Fatalf("rest = %v, want [alice]", rest)
	}
}

func TestPrintUserList(t *testing.T) {
	db := testDB(t)
	insertUser(t, db, "alice", "learner", false, true, "en", 12, "girl01")
	insertUser(t, db, "admin", "admin", true, true, "ro", 40, "boy02")
	insertUser(t, db, "pending", "learner", false, false, "de", 20, nil)

	var out bytes.Buffer
	if err := printUserList(&out, db); err != nil {
		t.Fatalf("print list: %v", err)
	}
	output := out.String()
	for _, username := range []string{"alice", "admin", "pending"} {
		if !strings.Contains(output, username) {
			t.Errorf("output missing username %q:\n%s", username, output)
		}
	}
	for _, status := range []string{"active", "disabled", "pending"} {
		if !strings.Contains(output, status) {
			t.Errorf("output missing status %q:\n%s", status, output)
		}
	}
	if !strings.Contains(output, "-") {
		t.Errorf("output missing avatar placeholder:\n%s", output)
	}
}

func TestPrintUserListEmpty(t *testing.T) {
	db := testDB(t)
	var out bytes.Buffer
	if err := printUserList(&out, db); err != nil {
		t.Fatalf("print list: %v", err)
	}
	if out.String() != "No users.\n" {
		t.Fatalf("output = %q, want %q", out.String(), "No users.\n")
	}
}
