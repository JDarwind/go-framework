package integration

import (
	"strconv"

	"github.com/JDarwind/go-framework/database"
	"github.com/JDarwind/go-framework/database_drivers/mysql"
	"github.com/JDarwind/go-framework/database_drivers/postgres"
	"github.com/JDarwind/go-framework/feature"
	"github.com/JDarwind/go-framework/types"
)

func (s *DatabaseIntegrationSuite) TestDatabaseFeatureFromEnv() {
	pg, my := s.Config.Postgres, s.Config.Mysql
	for k, v := range map[string]string{
		"DB_HOST": pg.Host, "DB_PORT": pg.Port, "DB_DATABASE": pg.Database,
		"DB_USERNAME": pg.User, "DB_PASSWORD": pg.Password,
		"DB_LEGACY_HOST": my.Host, "DB_LEGACY_PORT": strconv.Itoa(my.Port), "DB_LEGACY_DATABASE": my.Database,
		"DB_LEGACY_USERNAME": my.User, "DB_LEGACY_PASSWORD": my.Password,
	} {
		s.T().Setenv(k, v)
	}

	err := feature.Start(&types.Config{Databases: map[string]database.Connector{
		"default": postgres.FromEnv,
		"legacy":  mysql.FromEnv,
	}}, feature.Flags{feature.Database: true})
	s.Require().NoError(err)

	for _, name := range []string{"default", "legacy"} {
		db, err := database.GetDatabaseManager().GetDatabaseConnection(name)
		s.Require().NoError(err)
		s.True(db.IsConnected())
		s.NoError(db.Close())
	}
}
