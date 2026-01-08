package migrations

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrVersionApplied = errors.New("schema version already applied")

func ApplyFile(ctx context.Context, databaseURL, filePath string) (string, error) {
	version, err := versionFromFile(filePath)
	if err != nil {
		return "", err
	}
	payload, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("read migration file: %w", err)
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return "", fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return "", fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	applied, err := versionApplied(ctx, tx, version)
	if err != nil {
		return "", err
	}
	if applied {
		return version, ErrVersionApplied
	}
	if _, err = tx.Exec(ctx, string(payload)); err != nil {
		return "", fmt.Errorf("apply migration: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit migration: %w", err)
	}
	return version, nil
}

func versionApplied(ctx context.Context, tx pgx.Tx, version string) (bool, error) {
	exists, err := schemaVersionsTableExists(ctx, tx)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	var count int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(1)
		FROM schema_versions
		WHERE version = $1
	`, version).Scan(&count); err != nil {
		return false, fmt.Errorf("check schema version: %w", err)
	}
	return count > 0, nil
}

func schemaVersionsTableExists(ctx context.Context, tx pgx.Tx) (bool, error) {
	var name *string
	if err := tx.QueryRow(ctx, "SELECT to_regclass('public.schema_versions')").Scan(&name); err != nil {
		return false, fmt.Errorf("check schema_versions existence: %w", err)
	}
	return name != nil, nil
}

func versionFromFile(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("migration file path is required")
	}
	if filepath.Ext(path) != ".sql" {
		return "", fmt.Errorf("migration file must be a .sql file: %s", path)
	}
	base := strings.TrimSuffix(filepath.Base(path), ".sql")
	if base == "" {
		return "", fmt.Errorf("migration file name is missing version: %s", path)
	}
	return base, nil
}
