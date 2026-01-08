package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"chronicler/internal/migrations"
)

func runMigrate(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("migrate", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	filePath := flags.String("file", "", "path to migration file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *filePath == "" {
		return errors.New("migration file is required (--file)")
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	version, err := migrations.ApplyFile(ctx, databaseURL, *filePath)
	if err != nil {
		if errors.Is(err, migrations.ErrVersionApplied) {
			return fmt.Errorf("schema version already applied: %s", version)
		}
		return err
	}
	fmt.Printf("Applied schema version %s\n", version)
	return nil
}
