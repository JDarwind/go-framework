package integration

import (
	"time"

	"github.com/JDarwind/go-framework/database_drivers/mysql"
)

func (s *DatabaseIntegrationSuite) TestMysqlConnection() {
	my := s.Config.Mysql
	cfg := mysql.MysqlConfig{
		Username:       my.User,
		Password:       my.Password,
		Host:           my.Host,
		Port:           my.Port,
		Database:       my.Database,
		ConnectionName: "mysql-integration-test",
	}
	driver := mysql.NewMysqlDriver(cfg)

	done := make(chan error, 1)
	go func() { done <- driver.Connect() }()
	select {
	case err := <-done:
		s.Require().NoError(err)
	case <-time.After(10 * time.Second):
		s.FailNow("Connect deadlocked")
	}
	s.True(driver.IsConnected())

	// a rejected registration must leave the second driver disconnected
	duplicate := mysql.NewMysqlDriver(cfg)
	s.Error(duplicate.Connect())
	s.False(duplicate.IsConnected())

	s.NoError(driver.Close())
}
