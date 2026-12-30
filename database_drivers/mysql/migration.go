package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	driver "github.com/go-sql-driver/mysql"
	migratedb "github.com/golang-migrate/migrate/v4/database"
	mysqlmigrate "github.com/golang-migrate/migrate/v4/database/mysql"
)

const errUnknownDatabase = 1049

// CreateDatabaseIfMissing implements migration.Migratable.
// The user needs the CREATE privilege only when the database is missing.
func (m *MysqlDriver) CreateDatabaseIfMissing(ctx context.Context) error {
	db, err := sql.Open("mysql", dsn(m.cfg))
	if err != nil {
		return err
	}
	defer db.Close()

	err = db.PingContext(ctx)
	var mysqlErr *driver.MySQLError
	if !errors.As(err, &mysqlErr) || mysqlErr.Number != errUnknownDatabase {
		return err
	}

	server := m.cfg
	server.Database = ""
	admin, err := sql.Open("mysql", dsn(server))
	if err != nil {
		return err
	}
	defer admin.Close()

	_, err = admin.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS `"+strings.ReplaceAll(m.cfg.Database, "`", "``")+"`")
	return err
}

// MigrationDriver implements migration.Migratable.
func (m *MysqlDriver) MigrationDriver() (migratedb.Driver, error) {
	cfg, err := driver.ParseDSN(dsn(m.cfg))
	if err != nil {
		return nil, err
	}
	cfg.MultiStatements = true // a migration file may hold several statements

	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	migrationDriver, err := mysqlmigrate.WithInstance(db, &mysqlmigrate.Config{})
	if err != nil {
		db.Close()
		return nil, err
	}
	return migrationDriver, nil
}
