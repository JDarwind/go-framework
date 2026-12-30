package migration

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	migratedb "github.com/golang-migrate/migrate/v4/database"
)

type fakeDB struct{}

func (fakeDB) Connect() error                                { return nil }
func (fakeDB) Close() error                                  { return nil }
func (fakeDB) IsConnected() bool                             { return false }
func (fakeDB) CreateDatabaseIfMissing(context.Context) error { return nil }
func (fakeDB) MigrationDriver() (migratedb.Driver, error)    { return nil, errors.New("opened") }

func TestMigrator(t *testing.T) {
	if _, err := New(fakeDB{}, nil); err == nil {
		t.Fatal("nil source must fail")
	}

	empty, err := New(fakeDB{}, fstest.MapFS{"README.md": {}})
	if err != nil {
		t.Fatal(err)
	}
	if err := empty.Up(); err != nil {
		t.Fatalf("no migrations must not open the database: %v", err)
	}

	m, _ := New(fakeDB{}, fstest.MapFS{"000001_a.up.sql": {}})
	if err := m.Up(); err == nil {
		t.Fatal("driver error must be returned")
	}

	GetMigrationManager().Add(m, "")
	if got, err := GetMigrationManager().Get("default"); err != nil || got != m {
		t.Fatalf("manager: %v %v", got, err)
	}
	if _, err := GetMigrationManager().Get("missing"); err == nil {
		t.Fatal("unknown connection must fail")
	}
}
