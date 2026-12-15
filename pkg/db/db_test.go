package db

import (
	"testing"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/stretchr/testify/assert"
)

func TestGetURLTLSMode(t *testing.T) {
	original := config.LoadedConfig
	t.Cleanup(func() {
		config.LoadedConfig = original
	})

	config.LoadedConfig = config.Configuration{
		Loaded: true,
		Database: config.Database{
			Host:     "db.example",
			Port:     5432,
			User:     "app",
			Password: "secret",
			Name:     "postgres",
		},
	}

	withoutCA := GetUrl()
	assert.Contains(t, withoutCA, "host=db.example")
	assert.Contains(t, withoutCA, "sslmode=disable")
	assert.NotContains(t, withoutCA, "sslrootcert")

	config.LoadedConfig.Database.CACertPath = "/certs/rds-ca.pem"
	withCA := GetUrl()
	assert.Contains(t, withCA, "sslmode=verify-full")
	assert.Contains(t, withCA, "sslrootcert=/certs/rds-ca.pem")
}
