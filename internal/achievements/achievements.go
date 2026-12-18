// Package achievements loads and persists each user's achievements and
// learning notes for chat context injection. One row per user keyed by user
// id; the epoch-seconds timestamp follows the lesson-session convention.
package achievements

import (
	"database/sql"
	"errors"
	"time"
)

type executor interface {
	Exec(string, ...any) (sql.Result, error)
}

// Load returns the stored achievements text for userID, or "" when no row
// exists yet.
func Load(db *sql.DB, userID int64) (string, error) {
	var text string
	err := db.QueryRow("SELECT achievements FROM user_achievements WHERE user_id = ?", userID).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return text, nil
}

// Save upserts the achievements text for userID with the current unix
// timestamp.
func Save(db executor, userID int64, text string) error {
	_, err := db.Exec(
		"INSERT INTO user_achievements (user_id, achievements, updated_at) VALUES (?, ?, ?) ON CONFLICT(user_id) DO UPDATE SET achievements = excluded.achievements, updated_at = excluded.updated_at",
		userID, text, time.Now().Unix(),
	)
	return err
}
