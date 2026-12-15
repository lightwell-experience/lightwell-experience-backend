package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db"
	"github.com/rs/zerolog/log"
)

func main() {
	config.Load()
	config.ConfigureLogging()

	args := os.Args
	if len(args) < 2 {
		log.Fatal().Msg("Requires arguments: up, down, or new.")
	}

	switch args[1] {
	case "new":
		if len(args) < 3 || args[2] == "" {
			log.Fatal().Msg("usage: dbmigrate new <name>")
		}
		if err := createMigrationFile(args[2]); err != nil {
			log.Fatal().Err(err).Msg("Failed to create migration")
		}
	case "up", "down":
		if err := runMigration(args[1], args[2:]); err != nil {
			log.Fatal().Err(err).Msg("Failed to migrate")
		}
	default:
		log.Fatal().Msg("Requires arguments: up, down, or new.")
	}
}

func runMigration(direction string, args []string) error {
	connect, err := config.DatabaseConnection()
	if err != nil {
		return err
	}
	if !connect {
		log.Info().Msg("database host is empty, skipping migrations")
		return nil
	}

	fs := flag.NewFlagSet(direction, flag.ExitOnError)
	steps := fs.Int("steps", 0, "number of migrations to run")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := db.MigrateDB(db.GetUrl(), direction, *steps); err != nil {
		return err
	}
	log.Debug().Msgf("Successfully migrated %s", direction)
	return nil
}

func createMigrationFile(migrationName string) error {
	datetime := time.Now().Format("20060102150405")
	migrationName = filepath.Base(migrationName)

	filenameUp := filepath.Join("db", "migrations", fmt.Sprintf("%s_%s.up.sql", datetime, migrationName))
	filenameDown := filepath.Join("db", "migrations", fmt.Sprintf("%s_%s.down.sql", datetime, migrationName))
	migrationTemplate := "" +
		"BEGIN;\n" +
		"-- your migration here\n" +
		"COMMIT;\n"

	// Migration files are source, not secrets, so they stay world-readable.
	if err := os.WriteFile(filenameUp, []byte(migrationTemplate), 0o644); err != nil { //nolint:gosec // G306: SQL migrations are not secret
		return err
	}
	if err := os.WriteFile(filenameDown, []byte(migrationTemplate), 0o644); err != nil { //nolint:gosec // G306: SQL migrations are not secret
		return err
	}
	return os.WriteFile(db.LatestMigrationFile, []byte(datetime+"\n"), 0o644) //nolint:gosec // G306: timestamp file is not secret
}
