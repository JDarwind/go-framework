package config

import (
	"testing"

	"github.com/JDarwind/go-framework/types"
)

func TestDefaults(t *testing.T) {
	t.Setenv("APP_PORT", "")
	cfg := NewConfigManager(&ConfigOptions{ApplicationConfigs: "x"}).GetConfig()
	if cfg.ProjectConfig.Server.Port != "8081" || cfg.ProjectConfig.Server.Prefix != "/" || cfg.ApplicationConfigs != "x" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestHooks(t *testing.T) {
	cfg := NewConfigManager(&ConfigOptions{
		ApplicationConfigs: "x",
		ProjectConfig:      func() *types.ProjectConfig { return &types.ProjectConfig{Server: types.Server{Port: "1"}} },
		ApplicationConfig:  func(v any) any { return v.(string) + "y" },
	}).GetConfig()
	if cfg.ProjectConfig.Server.Port != "1" || cfg.ApplicationConfigs != "xy" {
		t.Fatalf("hooks not applied: %+v", cfg)
	}
}
