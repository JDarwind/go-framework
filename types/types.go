package types

import (
	"github.com/JDarwind/go-framework/database"
	"github.com/JDarwind/go-framework/migration"
)

type Server struct {
	Port   string
	Prefix string
}

type ProjectConfig struct {
	Server Server
}

type Config struct {
	ProjectConfig *ProjectConfig
	// Databases is used by the feature.Database feature.
	Databases map[string]database.Connector
	// Migrations is used by the feature.Migration feature.
	Migrations         migration.Config
	ApplicationConfigs any
}
