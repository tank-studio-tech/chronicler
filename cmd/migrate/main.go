package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	defaultMigrationsPath  = "/migrations"
	migrationsPathFallback = "./migrations"
	waitTimeout            = 60 * time.Second
	waitInterval           = 2 * time.Second
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	migrationsPath, err := resolveMigrationsPath(os.Getenv("MIGRATIONS_PATH"))
	if err != nil {
		log.Fatal(err)
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("close database: %v", err)
		}
	}()

	if err := waitForDatabase(db); err != nil {
		log.Fatalf("database not ready: %v", err)
	}

	driver, err := postgres.WithInstance(db, &postgres.Config{
		MigrationsTable: "schema_migrations",
	})
	if err != nil {
		log.Fatalf("init migration driver: %v", err)
	}

	sourceURL := fmt.Sprintf("file://%s", migrationsPath)
	migrator, err := migrate.NewWithDatabaseInstance(sourceURL, "postgres", driver)
	if err != nil {
		log.Fatalf("init migrator: %v", err)
	}

	if err := migrator.Up(); err != nil && err != migrate.ErrNoChange {
		log.Fatalf("apply migrations: %v", err)
	}

	log.Printf("migrations applied from %s", migrationsPath)
}

func resolveMigrationsPath(configuredPath string) (string, error) {
	candidates := []string{
		configuredPath,
		defaultMigrationsPath,
		migrationsPathFallback,
	}

	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		abs, err := filepath.Abs(candidate)
		if err != nil {
			return "", fmt.Errorf("resolve migrations path %q: %w", candidate, err)
		}
		if _, err := os.Stat(abs); err == nil {
			return abs, nil
		}
	}

	return "", fmt.Errorf("migrations path not found (checked %q, %q)", defaultMigrationsPath, migrationsPathFallback)
}

func waitForDatabase(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()

	for {
		if err := db.PingContext(ctx); err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		time.Sleep(waitInterval)
	}
}
