package migration

import (
	"fmt"
	"sync"
)

// MigrationManager holds the migrators by connection name.
type MigrationManager struct {
	mu        sync.RWMutex
	migrators map[string]Migrator
}

var (
	migrationManager *MigrationManager
	once             sync.Once
)

func GetMigrationManager() *MigrationManager {
	once.Do(func() {
		migrationManager = &MigrationManager{migrators: map[string]Migrator{}}
	})
	return migrationManager
}

// Add registers the migrator of a connection, replacing the previous one.
func (manager *MigrationManager) Add(m Migrator, name string) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	manager.migrators[connectionName(name)] = m
}

func (manager *MigrationManager) Get(name string) (Migrator, error) {
	name = connectionName(name)

	manager.mu.RLock()
	defer manager.mu.RUnlock()

	m, ok := manager.migrators[name]
	if !ok {
		return nil, fmt.Errorf("migrator of connection %s not found", name)
	}
	return m, nil
}

func connectionName(name string) string {
	if name == "" {
		return "default"
	}
	return name
}
