package feature

import (
	"errors"
	"strings"
	"testing"

	"github.com/JDarwind/go-framework/database"
	"github.com/JDarwind/go-framework/database_drivers/mysql"
	"github.com/JDarwind/go-framework/types"
)

func TestStart(t *testing.T) {
	called := false
	cfg := &types.Config{Databases: map[string]database.Connector{
		"default": func(string) (database.Database, error) {
			called = true
			return nil, errors.New("boom")
		},
	}}

	if err := Start(cfg, Flags{Database: false}); err != nil || called {
		t.Fatalf("off: err=%v called=%v", err, called)
	}
	if err := Start(cfg, Flags{Database: true}); err == nil || !strings.Contains(err.Error(), "feature database") {
		t.Fatalf("on: %v", err)
	}
	if err := Start(&types.Config{}, Flags{Database: true}); err == nil {
		t.Fatal("on without databases must fail")
	}
}

func TestStartMigration(t *testing.T) {
	called := false
	cfg := &types.Config{Databases: map[string]database.Connector{
		"default": func(string) (database.Database, error) {
			called = true
			return nil, errors.New("boom")
		},
	}}

	if err := Start(cfg, Flags{Migration: true}); err != nil || called {
		t.Fatalf("without database: err=%v called=%v", err, called)
	}

	both := Flags{Database: true, Migration: true}
	cfg.Migrations.Connection = "missing"
	if err := Start(cfg, both); err == nil || !strings.Contains(err.Error(), "not declared") {
		t.Fatalf("missing connection: %v", err)
	}

	// A real driver, never connected: the missing source is reported first.
	cfg = &types.Config{Databases: map[string]database.Connector{
		"default": func(string) (database.Database, error) {
			return mysql.NewMysqlDriver(mysql.MysqlConfig{}), nil
		},
	}}
	if err := Start(cfg, both); err == nil || !strings.Contains(err.Error(), "migration source") {
		t.Fatalf("missing source: %v", err)
	}
}
