// Package persistence opens the configured SQLite database before serving
// requests.
// Foreign-key enforcement and a busy timeout are enabled through the DSN, and
// the shared pool is limited to five connections.
package persistence

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// Connect opens the SQLite database at databasePath and returns the shared pool.
func Connect(databasePath string) (*sql.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", databasePath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(5)
	return db, nil
}
