package types

import "github.com/JDarwind/go-framework/database"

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
	Databases          map[string]database.Connector
	ApplicationConfigs any
}
