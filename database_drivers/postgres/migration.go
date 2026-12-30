package postgres

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	migratedb "github.com/golang-migrate/migrate/v4/database"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	maintenanceDatabase = "postgres"

	codeInvalidCatalogName = "3D000"
	codeDuplicateDatabase  = "42P04"
	codeDuplicateSchema    = "42P06"
	codeUniqueViolation    = "23505" // two instances creating at the same time
)

// CreateDatabaseIfMissing implements migration.Migratable.
func (p *PostgresPGXNativeDriver) CreateDatabaseIfMissing(ctx context.Context) error {
	return createDatabaseIfMissing(ctx, p.postgresConfig)
}

// MigrationDriver implements migration.Migratable.
func (p *PostgresPGXNativeDriver) MigrationDriver() (migratedb.Driver, error) {
	return migrationDriver(p.postgresConfig)
}

// CreateDatabaseIfMissing implements migration.Migratable.
func (p *PostgresPGXStdDriver) CreateDatabaseIfMissing(ctx context.Context) error {
	return createDatabaseIfMissing(ctx, p.postgresConfig)
}

// MigrationDriver implements migration.Migratable.
func (p *PostgresPGXStdDriver) MigrationDriver() (migratedb.Driver, error) {
	return migrationDriver(p.postgresConfig)
}

// createDatabaseIfMissing needs the maintenance database and CREATEDB only when the target is missing.
// A schema other than public is created too.
func createDatabaseIfMissing(ctx context.Context, cfg PostgresConfig) error {
	db, err := sql.Open("pgx", dsn(cfg))
	if err != nil {
		return err
	}
	defer db.Close()

	err = db.PingContext(ctx)
	if hasCode(err, codeInvalidCatalogName) {
		err = createDatabase(ctx, cfg)
	}
	if err != nil {
		return err
	}

	// A search_path list or a quoted name is left to the user.
	if cfg.Schema == defaultSchema || strings.ContainsAny(cfg.Schema, `,"$`) {
		return nil
	}
	schema := strings.ToLower(cfg.Schema) // as Postgres reads an unquoted search_path
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname = $1)", schema).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err = db.ExecContext(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize())
	if hasCode(err, codeDuplicateSchema, codeUniqueViolation) {
		return nil
	}
	return err
}

func createDatabase(ctx context.Context, cfg PostgresConfig) error {
	name := cfg.Database
	cfg.Database = maintenanceDatabase
	db, err := sql.Open("pgx", dsn(cfg))
	if err != nil {
		return err
	}
	defer db.Close()

	_, err = db.ExecContext(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize())
	if hasCode(err, codeDuplicateDatabase, codeUniqueViolation) {
		return nil
	}
	return err
}

func hasCode(err error, codes ...string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && slices.Contains(codes, pgErr.Code)
}

func migrationDriver(cfg PostgresConfig) (migratedb.Driver, error) {
	db, err := sql.Open("pgx", dsn(cfg))
	if err != nil {
		return nil, err
	}
	driver, err := pgxmigrate.WithInstance(db, &pgxmigrate.Config{})
	if err != nil {
		db.Close()
		return nil, err
	}
	return driver, nil
}
