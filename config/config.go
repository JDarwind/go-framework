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
	ApplicationConfigs       any
	// Both hooks run after the .env file is loaded.
	ProjectConfig     func() *types.ProjectConfig
	ApplicationConfig func(any) any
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

	cm.configurations = &types.Config{}

	envFile, err := filepath.Abs(cm.environmentFileLocaltion)
	if err != nil {
		log.Fatal(err)
	}

	_ = godotenv.Load(envFile)

	projectConfig := options.ProjectConfig
	if projectConfig == nil {
		projectConfig = defaultProjectConfig
	}
	cm.configurations.ProjectConfig = projectConfig()

	cm.configurations.ApplicationConfigs = options.ApplicationConfigs
	if options.ApplicationConfig != nil {
		cm.configurations.ApplicationConfigs = options.ApplicationConfig(options.ApplicationConfigs)
	}
	return cm.configurations
}

func defaultProjectConfig() *types.ProjectConfig {
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8081"
	}
	return &types.ProjectConfig{Server: types.Server{Prefix: "/", Port: port}}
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
