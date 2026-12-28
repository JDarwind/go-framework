package database

import (
	"fmt"
	"strings"
)

// Connector builds the not yet connected database for the named connection.
type Connector func(name string) (Database, error)

// ConnectAll builds and connects every declared database; drivers register themselves.
func ConnectAll(connectors map[string]Connector) error {
	if len(connectors) == 0 {
		return fmt.Errorf("no database declared in the configuration")
	}
	for name, connector := range connectors {
		db, err := connector(name)
		if err != nil {
			return fmt.Errorf("database %s: %w", name, err)
		}
		if err := db.Connect(); err != nil {
			return fmt.Errorf("database %s: %w", name, err)
		}
	}
	return nil
}

// EnvPrefix is the prefix of the environment variables of a connection:
// DB_ for "default", DB_<NAME>_ for the others.
func EnvPrefix(name string) string {
	if name == "" || name == "default" {
		return "DB_"
	}
	return "DB_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_")) + "_"
}
