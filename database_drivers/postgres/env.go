package postgres

import (
	"fmt"
	"net"
	"net/url"
	"strconv"

	"github.com/JDarwind/go-framework/config"
	"github.com/JDarwind/go-framework/database"
)

// FromEnv is a database.Connector using the native pgx pool.
func FromEnv(name string) (database.Database, error) {
	return fromEnv(PostgresPGXNative, name)
}

// StdlibFromEnv is a database.Connector using database/sql.
func StdlibFromEnv(name string) (database.Database, error) {
	return fromEnv(PostgresPGXStdlib, name)
}

func fromEnv(driver PostgresDriverType, name string) (database.Database, error) {
	cfg, err := configFromEnv(name)
	if err != nil {
		return nil, err
	}
	cfg.DriverType = driver
	return NewPostgresDriver(driver, cfg)
}

func configFromEnv(name string) (PostgresConfig, error) {
	p := database.EnvPrefix(name)
	sslMode := SSLMode(config.GetEnv(p+"SSLMODE", string(SSLDisable)))
	cfg := PostgresConfig{
		Host:           config.GetEnv(p+"HOST", "localhost"),
		Port:           config.GetEnv(p+"PORT", "5432"),
		Database:       config.GetEnv(p+"DATABASE", ""),
		Username:       config.GetEnv(p+"USERNAME", ""),
		Password:       config.GetEnv(p+"PASSWORD", ""),
		Schema:         config.GetEnv(p+"SCHEMA", defaultSchema),
		SslMode:        &sslMode,
		ConnectionName: name,
	}
	if cfg.Database == "" || cfg.Username == "" {
		return cfg, fmt.Errorf("%sDATABASE and %sUSERNAME are required", p, p)
	}
	if _, err := strconv.ParseUint(cfg.Port, 10, 16); err != nil {
		return cfg, fmt.Errorf("%sPORT is not a valid port: %q", p, cfg.Port)
	}
	return cfg, nil
}

// dsn escapes every part, so passwords may contain any character.
func dsn(cfg PostgresConfig) string {
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.Username, cfg.Password),
		Host:   net.JoinHostPort(cfg.Host, cfg.Port),
		Path:   "/" + cfg.Database,
		RawQuery: url.Values{
			"sslmode":     {string(*cfg.SslMode)},
			"search_path": {cfg.Schema},
		}.Encode(),
	}
	return u.String()
}
