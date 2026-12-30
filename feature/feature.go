// Package feature holds the switches for what the framework can start.
// The application only says on or off; each feature takes its settings from types.Config.
package feature

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"time"

	"github.com/JDarwind/go-framework/database"
	"github.com/JDarwind/go-framework/migration"
	"github.com/JDarwind/go-framework/types"
)

// Name identifies a framework feature.
type Name string

const (
	// Database connects, at startup, every entry of types.Config.Databases and registers
	// it in database.GetDatabaseManager() under the same name.
	//
	// Configuration: types.Config.Databases, for example {"default": postgres.FromEnv}.
	//
	// Environment, for the "default" connection: DB_HOST, DB_PORT, DB_DATABASE (required),
	// DB_USERNAME (required), DB_PASSWORD; Postgres also reads DB_SCHEMA and DB_SSLMODE.
	// Any other connection adds its name: "analytics" reads DB_ANALYTICS_HOST and so on.
	Database Name = "database"

	// Migration creates, at startup, the database of one connection when it is missing and
	// applies the pending golang-migrate migrations. It runs only when Database is on.
	// The migrator is registered in migration.GetMigrationManager() under the connection name.
	//
	// Configuration: types.Config.Migrations: Source (required) and Connection ("default").
	// The database name is the one of the connection (DB_DATABASE for "default").
	Migration Name = "migration"

	// WebAPI serves the router given to framework.Framework.Routes. It is started by
	// package framework, not by Start.
	//
	// Configuration: types.Config.ProjectConfig.Server: Host, Port and Prefix.
	//
	// Environment, when left empty: APP_HOST (all interfaces) and APP_PORT (8081).
	WebAPI Name = "webapi"
)

// Flags says which features are on. A missing feature is off.
type Flags map[Name]bool

// Start starts the features that are on and stops at the first error.
func Start(cfg *types.Config, flags Flags) error {
	if !flags[Database] {
		if flags[Migration] {
			slog.Warn("feature skipped: it needs the database feature", "feature", Migration)
		}
		return nil
	}

	connectors := cfg.Databases
	var migrator migration.Migrator
	connection := cmp.Or(cfg.Migrations.Connection, "default")
	if flags[Migration] {
		// Before connecting: connecting to a missing database fails.
		db, m, err := prepareMigration(cfg, connection)
		if err != nil {
			return fmt.Errorf("feature %s: %w", Migration, err)
		}
		migrator = m
		connectors = maps.Clone(connectors)
		connectors[connection] = func(string) (database.Database, error) { return db, nil }
	}

	if err := database.ConnectAll(connectors); err != nil {
		return fmt.Errorf("feature %s: %w", Database, err)
	}

	if migrator != nil {
		migration.GetMigrationManager().Add(migrator, connection)
		if err := migrator.Up(); err != nil {
			return fmt.Errorf("feature %s: %w", Migration, err)
		}
	}
	return nil
}

// prepareMigration builds the connection to migrate and creates its database when missing.
func prepareMigration(cfg *types.Config, connection string) (database.Database, migration.Migrator, error) {
	connector := cfg.Databases[connection]
	if connector == nil {
		return nil, nil, fmt.Errorf("connection %s is not declared in the configuration", connection)
	}
	db, err := connector(connection)
	if err != nil {
		return nil, nil, fmt.Errorf("database %s: %w", connection, err)
	}
	migrator, err := migration.New(db, cfg.Migrations.Source)
	if err != nil {
		return nil, nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.(migration.Migratable).CreateDatabaseIfMissing(ctx); err != nil {
		return nil, nil, fmt.Errorf("database %s: %w", connection, err)
	}
	return db, migrator, nil
}
