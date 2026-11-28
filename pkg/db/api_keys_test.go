package db

import (
	"context"
	"crypto/sha256"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
)

const legacyToken = APIKeyPrefix + "legacy"

func migrateInitialSchema(t *testing.T, path string) {
	t.Helper()

	database, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func(action func() error) { _ = action() }(database.Close)

	migrationFS, err := fs.Sub(migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}

	provider, err := goose.NewProvider(goose.DialectSQLite3, database.DB, migrationFS)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := provider.UpTo(t.Context(), 1); err != nil {
		t.Fatal(err)
	}

	hash := sha256.Sum256([]byte(legacyToken))
	_, err = database.ExecContext(t.Context(), `INSERT INTO api_keys (id, name, token_hash, prefix, created_at, created_by) VALUES ('legacy', 'legacy', ?, 'rtr_api_legacy', 1, 'root')`, hash[:])
	if err != nil {
		t.Fatal(err)
	}
}

func TestMigrationKeepsExistingAPIKeysFullAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web.db")
	migrateInitialSchema(t, path)

	database, err := InitDB(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}

	defer func(action func() error) { _ = action() }(database.Close)

	key, err := AuthenticateAPIKey(t.Context(), database, legacyToken)
	if err != nil {
		t.Fatal(err)
	}

	if key.ReadOnly {
		t.Fatal("an API key created before the migration became read-only")
	}

	keys, err := ListAPIKeys(t.Context(), database)
	if err != nil {
		t.Fatal(err)
	}

	if len(keys) != 1 || keys[0].ReadOnly {
		t.Fatalf("listed legacy keys: %+v", keys)
	}
}

func TestReadOnlyAPIKeyRoundTrip(t *testing.T) {
	database, err := InitDB(context.Background(), filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatal(err)
	}

	defer func(action func() error) { _ = action() }(database.Close)

	created, token, err := NewAPIKey(t.Context(), database, "reader", "root", true)
	if err != nil {
		t.Fatal(err)
	}

	key, err := AuthenticateAPIKey(t.Context(), database, token)
	if err != nil {
		t.Fatal(err)
	}

	if !created.ReadOnly || !key.ReadOnly {
		t.Fatalf("read-only flag lost: created %+v, authenticated %+v", created, key)
	}
}

func TestInitDBAddsReadOnlyWhenGooseIsAhead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web.db")
	migrateInitialSchema(t, path)

	database, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	for version := 2; version <= 7; version++ {
		if _, err := database.ExecContext(t.Context(), `INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, 1)`, version); err != nil {
			t.Fatal(err)
		}
	}

	_ = database.Close()

	database, err = InitDB(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}

	defer func(action func() error) { _ = action() }(database.Close)

	key, err := AuthenticateAPIKey(t.Context(), database, legacyToken)
	if err != nil {
		t.Fatal(err)
	}

	if key.ReadOnly {
		t.Fatal("an API key created before the column existed became read-only")
	}

	if _, _, err := NewAPIKey(t.Context(), database, "reader", "root", true); err != nil {
		t.Fatal(err)
	}
}
