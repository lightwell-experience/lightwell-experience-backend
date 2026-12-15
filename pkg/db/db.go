package db

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/lib/pq"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db/store"
	"github.com/rs/zerolog/log"
)

// Queries is the process-wide sqlc store, set by Connect.
var Queries *store.Queries

// Pool is the process-wide pgx pool, set by Connect.
var Pool *pgxpool.Pool

// LatestMigrationFile records the timestamp of the newest migration.
const LatestMigrationFile = "./db/migrations.latest"

// GetUrl returns the Postgres connection string.
// sslmode=verify-full when a CA path is configured, and sslmode=disable otherwise.
func GetUrl() string {
	dbConfig := config.Get().Database
	connectStr := fmt.Sprintf(
		"user=%s password=%s dbname=%s host=%s port=%d",
		dbConfig.User,
		dbConfig.Password,
		dbConfig.Name,
		dbConfig.Host,
		dbConfig.Port,
	)
	if dbConfig.CACertPath == "" {
		return connectStr + " sslmode=disable"
	}
	return connectStr + fmt.Sprintf(" sslmode=verify-full sslrootcert=%s", dbConfig.CACertPath)
}

// Connect opens the process-wide pool and sqlc store.
func Connect() error {
	if Pool != nil {
		Pool.Close()
		Pool = nil
		Queries = nil
	}

	poolConfig, err := pgxpool.ParseConfig(GetUrl())
	if err != nil {
		return fmt.Errorf("failed to parse database config: %w", err)
	}
	limit := config.Get().Database.PoolLimit
	if limit > 0 && limit <= math.MaxInt32 {
		poolConfig.MaxConns = int32(limit) //nolint:gosec // limit is range-checked above
	}

	pool, err := pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		return fmt.Errorf("failed to ping database: %w", err)
	}

	Pool = pool
	Queries = store.New(pool)
	return nil
}

// Close shuts down the process-wide pool.
func Close() error {
	if Pool == nil {
		return nil
	}
	Pool.Close()
	Pool = nil
	Queries = nil
	return nil
}

func setupMigration(dbURL string) (*migrate.Migrate, error) {
	sqlDB, err := sql.Open("postgres", dbURL)
	if err != nil {
		return nil, fmt.Errorf("could not connect to database: %w", err)
	}

	driver, err := postgres.WithInstance(sqlDB, &postgres.Config{})
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("could not get database driver: %w", err)
	}

	m, err := migrate.NewWithDatabaseInstance("file://./db/migrations", "postgres", driver)
	if err != nil {
		return nil, fmt.Errorf("could not create migration instance: %w", err)
	}
	return m, nil
}

// MigrateDB runs migrations up or down. steps of 0 runs every pending migration.
func MigrateDB(dbURL string, direction string, steps ...int) error {
	m, err := setupMigration(dbURL)
	if err != nil {
		return fmt.Errorf("migration setup failed: %w", err)
	}
	defer func() {
		sourceErr, databaseErr := m.Close()
		if sourceErr != nil {
			log.Debug().Err(sourceErr).Msg("closing migration source")
		}
		if databaseErr != nil {
			log.Debug().Err(databaseErr).Msg("closing migration database")
		}
	}()

	if err = checkLatestMigrationFile(); err != nil {
		return err
	}

	var step int
	if len(steps) > 0 {
		step = steps[0]
	}

	switch direction {
	case "up":
		if step > 0 {
			err = m.Steps(step)
		} else {
			err = m.Up()
		}
	case "down":
		if step > 0 {
			err = m.Steps(-step)
		} else {
			err = m.Down()
		}
	default:
		return fmt.Errorf("unknown migration direction %q", direction)
	}

	if err == migrate.ErrNoChange {
		log.Debug().Msg("No new migrations.")
		return nil
	}
	if err != nil {
		log.Error().Err(err).Msg("Failed to migrate")
		previousMigrationVersion, versionErr := getPreviousMigrationVersion(m)
		if versionErr != nil {
			return versionErr
		}
		if previousMigrationVersion == 0 {
			if dropErr := m.Drop(); dropErr != nil {
				return dropErr
			}
		} else if forceErr := m.Force(previousMigrationVersion); forceErr != nil {
			return forceErr
		}
		return err
	}
	return nil
}

func getPreviousMigrationVersion(m *migrate.Migrate) (int, error) {
	migrationFileNames, err := getMigrationFiles()
	if err != nil {
		return 0, err
	}
	version, _, _ := m.Version()
	var datetimes []int
	for _, name := range migrationFileNames {
		nameArr := strings.Split(name, "_")
		datetime, convErr := strconv.Atoi(nameArr[0])
		if convErr != nil {
			continue
		}
		datetimes = append(datetimes, datetime)
	}
	if version > math.MaxInt {
		return 0, fmt.Errorf("invalid version: %d", version)
	}
	previousMigrationIndex := sort.IntSlice(datetimes).Search(int(version)) - 1
	if previousMigrationIndex < 0 || previousMigrationIndex >= len(datetimes) {
		return 0, nil
	}
	return datetimes[previousMigrationIndex], nil
}

func checkLatestMigrationFile() error {
	migrationFileNames, err := getMigrationFiles()
	if err != nil {
		return err
	}
	if len(migrationFileNames) == 0 {
		return fmt.Errorf("no migration files found")
	}
	last := migrationFileNames[len(migrationFileNames)-1]
	nameArr := strings.Split(last, "_")
	expectedLatest, err := os.ReadFile(LatestMigrationFile)
	if err != nil {
		return err
	}
	datetime := nameArr[0]
	trimmed := strings.TrimSpace(string(expectedLatest))
	if datetime != trimmed {
		return fmt.Errorf("latest migration from %v (%v) does not match found latest file (%v)", LatestMigrationFile, trimmed, datetime)
	}
	return nil
}

func getMigrationFiles() ([]string, error) {
	f, err := os.Open("./db/migrations")
	if err != nil {
		return nil, fmt.Errorf("failed to open migrations directory: %w", err)
	}
	defer f.Close()

	names, err := f.Readdirnames(0)
	if err != nil {
		return nil, fmt.Errorf("failed to read migration filenames: %w", err)
	}
	var migrationFileNames []string
	for _, name := range names {
		if strings.HasSuffix(name, ".sql") {
			migrationFileNames = append(migrationFileNames, name)
		}
	}
	slices.Sort(migrationFileNames)
	return migrationFileNames, nil
}
