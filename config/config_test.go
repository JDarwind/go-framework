package config

import (
	"testing"

	"github.com/JDarwind/go-framework/types"
)

func TestDefaults(t *testing.T) {
	t.Setenv("APP_PORT", "")
	cfg := NewConfigManager(nil).GetConfig()
	if cfg.ProjectConfig.Server.Port != "8081" || cfg.ProjectConfig.Server.Prefix != "/" || cfg.ApplicationConfigs != nil {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestOverride(t *testing.T) {
	t.Setenv("APP_PORT", "")
	cfg := NewConfigManager(&ConfigOptions{Config: func() *types.Config {
		return &types.Config{
			ProjectConfig:      &types.ProjectConfig{Server: types.Server{Port: "1"}},
			ApplicationConfigs: "x",
		}
	}}).GetConfig()
	if cfg.ProjectConfig.Server.Port != "1" || cfg.ProjectConfig.Server.Prefix != "/" || cfg.ApplicationConfigs != "x" {
		t.Fatalf("override not applied: %+v", cfg)
	}
}

func TestGetEnv(t *testing.T) {
	t.Setenv("FW_TEST", "")
	if got := GetEnv("FW_TEST", "d"); got != "d" {
		t.Fatalf("empty: %q", got)
	}
	t.Setenv("FW_TEST", "v")
	if got := GetEnv("FW_TEST", "d"); got != "v" {
		t.Fatalf("set: %q", got)
	}
}
