package config

import (
	"log"
	"os"
	"path/filepath"

	"github.com/JDarwind/go-framework/types"
	"github.com/joho/godotenv"
)

type ConfigOptions struct {
	EnvironmentFileLocaltion string
	// Config returns the application's settings. It is called after the .env file is loaded.
	Config func() *types.Config
}

type ConfigManager struct {
	environmentFileLocaltion string
	configurations           *types.Config
}

var configrationManager *ConfigManager = nil

func NewConfigManager(options *ConfigOptions) *ConfigManager {

	if options == nil {
		options = &ConfigOptions{}
	}

	envFile := ".env"
	if options.EnvironmentFileLocaltion != "" {
		envFile = options.EnvironmentFileLocaltion
	}

	cm := &ConfigManager{
		environmentFileLocaltion: envFile,
		configurations:           nil,
	}

	cm.loadConfig(options)

	configrationManager = cm
	return cm
}

func (cm *ConfigManager) loadConfig(options *ConfigOptions) *types.Config {
	if cm.configurations != nil {
		return cm.configurations
	}

	envFile, err := filepath.Abs(cm.environmentFileLocaltion)
	if err != nil {
		log.Fatal(err)
	}

	_ = godotenv.Load(envFile)

	if options.Config != nil {
		cm.configurations = options.Config()
	}
	if cm.configurations == nil {
		cm.configurations = &types.Config{}
	}
	applyDefaults(cm.configurations)
	return cm.configurations
}

// applyDefaults fills only what the application left empty.
func applyDefaults(cfg *types.Config) {
	if cfg.ProjectConfig == nil {
		cfg.ProjectConfig = &types.ProjectConfig{}
	}
	server := &cfg.ProjectConfig.Server
	if server.Host == "" {
		server.Host = GetEnv("APP_HOST", "")
	}
	if server.Port == "" {
		server.Port = GetEnv("APP_PORT", "8081")
	}
	if server.Prefix == "" {
		server.Prefix = "/"
	}
	if cfg.Migrations.Connection == "" {
		cfg.Migrations.Connection = "default"
	}
}

// GetEnv returns the environment variable, or defaultValue when it is unset or empty.
func GetEnv(name string, defaultValue string) string {
	if env := os.Getenv(name); env != "" {
		return env
	}
	return defaultValue
}

func GetConfigManager() *ConfigManager {
	if configrationManager == nil {
		panic("Config Manager not initialized")
	}
	return configrationManager
}

func (configManager *ConfigManager) GetConfig() *types.Config {
	return configManager.configurations
}
