package mysql

import (
	"testing"

	driver "github.com/go-sql-driver/mysql"
)

func TestConfigFromEnv(t *testing.T) {
	for _, k := range []string{"HOST", "PORT", "DATABASE", "USERNAME", "PASSWORD"} {
		t.Setenv("DB_"+k, "")
	}
	if _, err := configFromEnv("default"); err == nil {
		t.Fatal("missing database and username must fail")
	}

	t.Setenv("DB_DATABASE", "d")
	t.Setenv("DB_USERNAME", "u")
	t.Setenv("DB_PASSWORD", "p@ss/w:rd#1 ?")
	cfg, err := configFromEnv("default")
	if err != nil {
		t.Fatal(err)
	}

	parsed, err := driver.ParseDSN(dsn(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Passwd != cfg.Password || parsed.Addr != "localhost:3306" || parsed.DBName != "d" || !parsed.ParseTime {
		t.Fatalf("unexpected: %+v", parsed)
	}

	t.Setenv("DB_PORT", "abc")
	if _, err := configFromEnv("default"); err == nil {
		t.Fatal("invalid port must fail")
	}
}
