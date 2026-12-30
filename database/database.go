package database

import (
	"errors"
	"fmt"
	"maps"
	"sync"
)

type Database interface {
	Connect() error
	Close() error
	IsConnected() bool
}

type DatabaseManager struct {
	mu                     sync.RWMutex
	databaseConnectionsMap map[string]Database
}

var (
	databaseManager *DatabaseManager
	once            sync.Once
)

func GetDatabaseManager() *DatabaseManager {
	once.Do(func() {
		databaseManager = &DatabaseManager{
			databaseConnectionsMap: map[string]Database{},
		}
	})

	return databaseManager
}

func (dbManager *DatabaseManager) AddDatabaseToList(db Database, name string) (*DatabaseManager, error) {

	if err := validateConnectionName(name); err != nil {
		return dbManager, err
	}

	// Asked before locking the manager: drivers lock themselves before the manager in Close.
	connected := db.IsConnected()

	dbManager.mu.Lock()
	defer dbManager.mu.Unlock()

	if _, exists := dbManager.databaseConnectionsMap[name]; exists {
		return dbManager, fmt.Errorf("database %s already registered", name)
	}

	if !connected {
		return nil, fmt.Errorf("database %s not connected", name)
	}

	dbManager.databaseConnectionsMap[name] = db
	return dbManager, nil
}

func validateConnectionName(name string) error {
	if name == "" {
		return fmt.Errorf("connection name cannot be empty")
	}
	return nil
}

func (dbManager *DatabaseManager) RemoveDbFromList(name string) *DatabaseManager {
	dbManager.mu.Lock()
	defer dbManager.mu.Unlock()
	delete(dbManager.databaseConnectionsMap, name)
	return dbManager
}

// CloseAll closes and unregisters every registered database.
func CloseAll() error {
	manager := GetDatabaseManager()
	manager.mu.RLock()
	connections := maps.Clone(manager.databaseConnectionsMap)
	manager.mu.RUnlock()

	// Closed without the lock: drivers unregister themselves in Close.
	var errs []error
	for name, db := range connections {
		if err := db.Close(); err != nil {
			errs = append(errs, fmt.Errorf("database %s: %w", name, err))
		}
		manager.RemoveDbFromList(name)
	}
	return errors.Join(errs...)
}

func (dbManager *DatabaseManager) GetDatabaseConnection(name string) (Database, error) {
	if name == "" {
		name = "default"
	}

	dbManager.mu.RLock()
	defer dbManager.mu.RUnlock()

	db, ok := dbManager.databaseConnectionsMap[name]
	if !ok {
		return nil, fmt.Errorf("database connection with name %s not found", name)
	}

	return db, nil
}
