package postgres

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestConfigFromEnv(t *testing.T) {
	for _, k := range []string{"HOST", "PORT", "DATABASE", "USERNAME", "PASSWORD", "SCHEMA", "SSLMODE"} {
		t.Setenv("DB_ANALYTICS_"+k, "")
	}
	if _, err := configFromEnv("analytics"); err == nil {
		t.Fatal("missing database and username must fail")
	}

	t.Setenv("DB_ANALYTICS_DATABASE", "d")
	t.Setenv("DB_ANALYTICS_USERNAME", "u")
	t.Setenv("DB_ANALYTICS_PASSWORD", "p@ss/w:rd#1 ?")
	cfg, err := configFromEnv("analytics")
	if err != nil {
		t.Fatal(err)
	}

	parsed, err := pgx.ParseConfig(dsn(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Password != cfg.Password || parsed.Host != "localhost" || parsed.Port != 5432 ||
		parsed.Database != "d" || parsed.RuntimeParams["search_path"] != "public" {
		t.Fatalf("unexpected: %+v", parsed.Config)
	}

	t.Setenv("DB_ANALYTICS_PORT", "abc")
	if _, err := configFromEnv("analytics"); err == nil {
		t.Fatal("invalid port must fail")
	}
}
