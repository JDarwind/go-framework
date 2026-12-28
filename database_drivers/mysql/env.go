package mysql

import (
	"fmt"
	"net"
	"strconv"

	"github.com/JDarwind/go-framework/config"
	"github.com/JDarwind/go-framework/database"
	driver "github.com/go-sql-driver/mysql"
)

// FromEnv is a database.Connector for MySQL.
func FromEnv(name string) (database.Database, error) {
	cfg, err := configFromEnv(name)
	if err != nil {
		return nil, err
	}
	return NewMysqlDriver(cfg), nil
}

func configFromEnv(name string) (MysqlConfig, error) {
	p := database.EnvPrefix(name)
	cfg := MysqlConfig{
		Host:           config.GetEnv(p+"HOST", "localhost"),
		Database:       config.GetEnv(p+"DATABASE", ""),
		Username:       config.GetEnv(p+"USERNAME", ""),
		Password:       config.GetEnv(p+"PASSWORD", ""),
		ConnectionName: name,
	}
	if cfg.Database == "" || cfg.Username == "" {
		return cfg, fmt.Errorf("%sDATABASE and %sUSERNAME are required", p, p)
	}
	port, err := strconv.ParseUint(config.GetEnv(p+"PORT", "3306"), 10, 16)
	if err != nil {
		return cfg, fmt.Errorf("%sPORT is not a valid port: %w", p, err)
	}
	cfg.Port = int(port)
	return cfg, nil
}

func dsn(cfg MysqlConfig) string {
	c := driver.NewConfig()
	c.User = cfg.Username
	c.Passwd = cfg.Password
	c.Net = "tcp"
	c.Addr = net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	c.DBName = cfg.Database
	c.ParseTime = true
	return c.FormatDSN()
}
