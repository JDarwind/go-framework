package integration

import (
	"database/sql"
	"fmt"
	"testing/fstest"
	"time"

	"github.com/JDarwind/go-framework/database"
	"github.com/JDarwind/go-framework/database_drivers/mysql"
	"github.com/JDarwind/go-framework/database_drivers/postgres"
	"github.com/JDarwind/go-framework/feature"
	"github.com/JDarwind/go-framework/migration"
	"github.com/JDarwind/go-framework/types"
)

var testMigrations = fstest.MapFS{
	"000001_init.up.sql":   {Data: []byte("CREATE TABLE a (id INT);\nCREATE TABLE b (id INT);")},
	"000001_init.down.sql": {Data: []byte("DROP TABLE b;\nDROP TABLE a;")},
}

func (s *DatabaseIntegrationSuite) TestMigrationFeaturePostgres() {
	pg := s.Config.Postgres
	name := fmt.Sprintf("Mig-%d", time.Now().UnixNano()) // needs quoting
	for k, v := range map[string]string{
		"DB_MIG_HOST": pg.Host, "DB_MIG_PORT": pg.Port, "DB_MIG_DATABASE": name,
		"DB_MIG_USERNAME": pg.User, "DB_MIG_PASSWORD": pg.Password, "DB_MIG_SCHEMA": "app",
	} {
		s.T().Setenv(k, v)
	}
	s.checkMigration(postgres.FromEnv)
	s.T().Setenv("DB_MIG_DATABASE", name+"-std")
	s.checkMigration(postgres.StdlibFromEnv)
}

// Creating a database needs root on MySQL.
func (s *DatabaseIntegrationSuite) TestMigrationFeatureMysql() {
	my := s.Config.Mysql
	name := fmt.Sprintf("mig-%d", time.Now().UnixNano())
	s.checkMigration(func(connection string) (database.Database, error) {
		return mysql.NewMysqlDriver(mysql.MysqlConfig{
			Host: my.Host, Port: my.Port, Database: name, ConnectionName: connection,
			Username: "root", Password: "my-secret-pw",
		}), nil
	})

	db, err := sql.Open("mysql", fmt.Sprintf("root:my-secret-pw@tcp(%s:%d)/", my.Host, my.Port))
	s.Require().NoError(err)
	defer db.Close()
	_, err = db.Exec("DROP DATABASE `" + name + "`")
	s.NoError(err)
}

func (s *DatabaseIntegrationSuite) checkMigration(connector database.Connector) {
	cfg := &types.Config{
		Databases:  map[string]database.Connector{"mig": connector},
		Migrations: migration.Config{Connection: "mig", Source: testMigrations},
	}
	for boot := range 2 {
		s.Require().NoError(feature.Start(cfg, feature.Flags{feature.Database: true, feature.Migration: true}), "boot %d", boot)

		migrator, err := migration.GetMigrationManager().Get("mig")
		s.Require().NoError(err)
		version, dirty, err := migrator.Version()
		s.Require().NoError(err)
		s.Equal(uint(1), version)
		s.False(dirty)
		if boot == 1 {
			s.Require().NoError(migrator.Steps(-1))
			version, _, err = migrator.Version()
			s.Require().NoError(err)
			s.Zero(version)
		}

		db, err := database.GetDatabaseManager().GetDatabaseConnection("mig")
		s.Require().NoError(err)
		s.Require().NoError(db.Close())
	}
}
