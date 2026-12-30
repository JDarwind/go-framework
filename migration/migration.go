// Package migration applies golang-migrate migrations to a declared database connection.
package migration

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/JDarwind/go-framework/database"
	"github.com/golang-migrate/migrate/v4"
	migratedb "github.com/golang-migrate/migrate/v4/database"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// Config is used by the feature.Migration feature.
type Config struct {
	// Connection is the entry of types.Config.Databases to migrate; empty means "default".
	Connection string
	// Source holds the NNNNNN_name.up.sql and .down.sql files in its root.
	Source fs.FS
}

// Migratable is implemented by the database drivers that can be migrated.
// Neither method needs the database to be connected.
type Migratable interface {
	CreateDatabaseIfMissing(ctx context.Context) error
	// MigrationDriver opens a dedicated connection; closing the driver closes it.
	MigrationDriver() (migratedb.Driver, error)
}

// Migrator runs the migrations of one connection. Every call opens and closes its own connection.
type Migrator interface {
	// Up applies every pending migration.
	Up() error
	// Steps applies n migrations, or rolls back -n when n is negative.
	Steps(n int) error
	// Version is 0 when nothing has been applied.
	Version() (version uint, dirty bool, err error)
	// Force sets the version without running anything, to recover from a dirty state.
	Force(version int) error
}

type migrator struct {
	db     Migratable
	source fs.FS
}

// New returns the Migrator of db, connected or not.
func New(db database.Database, source fs.FS) (Migrator, error) {
	target, ok := db.(Migratable)
	if !ok {
		return nil, fmt.Errorf("%T does not support migrations", db)
	}
	if source == nil {
		return nil, errors.New("no migration source in the configuration")
	}
	return &migrator{db: target, source: source}, nil
}

func (m *migrator) run(action func(*migrate.Migrate) error) (err error) {
	src, err := iofs.New(m.source, ".")
	if err != nil {
		return err
	}
	// A source without migrations is not an error: there is nothing to do.
	if _, err := src.First(); errors.Is(err, fs.ErrNotExist) {
		return src.Close()
	}
	driver, err := m.db.MigrationDriver()
	if err != nil {
		src.Close()
		return err
	}
	runner, err := migrate.NewWithInstance("iofs", src, "database", driver)
	if err != nil {
		return errors.Join(err, src.Close(), driver.Close())
	}
	defer func() {
		sourceErr, databaseErr := runner.Close()
		err = errors.Join(err, sourceErr, databaseErr)
	}()

	if err := action(runner); !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

func (m *migrator) Up() error {
	return m.run((*migrate.Migrate).Up)
}

func (m *migrator) Steps(n int) error {
	return m.run(func(r *migrate.Migrate) error { return r.Steps(n) })
}

func (m *migrator) Version() (version uint, dirty bool, err error) {
	err = m.run(func(r *migrate.Migrate) error {
		version, dirty, err = r.Version()
		if errors.Is(err, migrate.ErrNilVersion) {
			return nil
		}
		return err
	})
	return version, dirty, err
}

func (m *migrator) Force(version int) error {
	return m.run(func(r *migrate.Migrate) error { return r.Force(version) })
}
