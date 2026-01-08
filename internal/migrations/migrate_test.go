package migrations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSchemaVersionsExistsAfterSchemaInstall(t *testing.T) {
	databaseURL := testDatabaseURL(t)
	pool := openPool(t, databaseURL)
	t.Cleanup(pool.Close)

	resetPublicSchema(t, pool)
	applySQLFile(t, pool, repoPath(t, "db", "schema.sql"))
	t.Cleanup(func() {
		resetPublicSchema(t, pool)
		applySQLFile(t, pool, repoPath(t, "db", "schema.sql"))
	})

	var exists bool
	if err := pool.QueryRow(context.Background(), `
		SELECT EXISTS (
			SELECT 1
			FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'schema_versions'
		)
	`).Scan(&exists); err != nil {
		t.Fatalf("check schema_versions: %v", err)
	}
	if !exists {
		t.Fatalf("schema_versions table missing after schema install")
	}
}

func TestApplyMigrationTwiceFails(t *testing.T) {
	databaseURL := testDatabaseURL(t)
	pool := openPool(t, databaseURL)
	t.Cleanup(pool.Close)

	resetPublicSchema(t, pool)
	t.Cleanup(func() {
		resetPublicSchema(t, pool)
		applySQLFile(t, pool, repoPath(t, "db", "schema.sql"))
	})

	migrationPath := repoPath(t, "migrations", "v0.1.0.sql")
	if _, err := ApplyFile(context.Background(), databaseURL, migrationPath); err != nil {
		t.Fatalf("apply migration: %v", err)
	}
	if _, err := ApplyFile(context.Background(), databaseURL, migrationPath); !errors.Is(err, ErrVersionApplied) {
		t.Fatalf("expected ErrVersionApplied, got %v", err)
	}
}

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	if value := os.Getenv("TEST_DATABASE_URL"); value != "" {
		return value
	}
	if value := os.Getenv("DATABASE_URL"); value != "" {
		return value
	}
	t.Skip("TEST_DATABASE_URL or DATABASE_URL must be set")
	return ""
}

func openPool(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	return pool
}

func resetPublicSchema(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
}

func applySQLFile(t *testing.T, pool *pgxpool.Pool, path string) {
	t.Helper()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read sql file: %v", err)
	}
	if _, err := pool.Exec(context.Background(), string(payload)); err != nil {
		t.Fatalf("apply sql file: %v", err)
	}
}

func repoPath(t *testing.T, parts ...string) string {
	t.Helper()
	root := findRepoRoot(t)
	return filepath.Join(append([]string{root}, parts...)...)
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(wd, "go.mod")); err == nil {
			return wd
		}
		next := filepath.Dir(wd)
		if next == wd {
			t.Fatalf("repo root not found from %s", wd)
		}
		wd = next
	}
}
