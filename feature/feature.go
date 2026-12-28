// Package feature holds the switches for what the framework can start.
// The application only says on or off; each feature takes its settings from types.Config.
package feature

import (
	"fmt"

	"github.com/JDarwind/go-framework/database"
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
)

// Flags says which features are on. A missing feature is off.
type Flags map[Name]bool

// Start starts the features that are on and stops at the first error.
func Start(cfg *types.Config, flags Flags) error {
	if flags[Database] {
		if err := database.ConnectAll(cfg.Databases); err != nil {
			return fmt.Errorf("feature %s: %w", Database, err)
		}
	}
	return nil
}
