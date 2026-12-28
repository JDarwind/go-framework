package feature

import (
	"errors"
	"strings"
	"testing"

	"github.com/JDarwind/go-framework/database"
	"github.com/JDarwind/go-framework/types"
)

func TestStart(t *testing.T) {
	called := false
	cfg := &types.Config{Databases: map[string]database.Connector{
		"default": func(string) (database.Database, error) {
			called = true
			return nil, errors.New("boom")
		},
	}}

	if err := Start(cfg, Flags{Database: false}); err != nil || called {
		t.Fatalf("off: err=%v called=%v", err, called)
	}
	if err := Start(cfg, Flags{Database: true}); err == nil || !strings.Contains(err.Error(), "feature database") {
		t.Fatalf("on: %v", err)
	}
	if err := Start(&types.Config{}, Flags{Database: true}); err == nil {
		t.Fatal("on without databases must fail")
	}
}
