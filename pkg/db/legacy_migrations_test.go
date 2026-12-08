package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func TestReportsTablesOnALegacyMigrationHistory(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "web.db")
	database, err := InitDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}

	for _, stmt := range []string{
		"DROP TABLE traffic_5m",
		"DELETE FROM goose_db_version WHERE version_id > 2",
		"INSERT INTO goose_db_version (version_id, is_applied) VALUES (3, 1), (4, 1), (5, 1), (6, 1)",
	} {
		if _, err := database.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}

	_ = database.Close()
	database, err = InitDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = database.Close() }()

	var name string
	if err := database.QueryRowContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'traffic_5m'").Scan(&name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			t.Fatal("traffic_5m was not created on a database that recorded legacy versions up to 6")
		}

		t.Fatal(err)
	}
}
