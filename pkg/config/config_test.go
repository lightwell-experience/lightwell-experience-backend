package config

import (
	"os"
	"testing"

	clowder "github.com/redhatinsights/app-common-go/pkg/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDatabaseConnectionSkipsWhenHostEmpty(t *testing.T) {
	restoreClowder(t)
	original := LoadedConfig
	t.Cleanup(func() {
		LoadedConfig = original
	})

	LoadedConfig = Configuration{Loaded: true, Database: Database{Host: ""}}
	connect, err := DatabaseConnection()
	require.NoError(t, err)
	assert.False(t, connect)

	LoadedConfig.Database.Host = "localhost"
	connect, err = DatabaseConnection()
	require.NoError(t, err)
	assert.True(t, connect)
}

func TestDatabaseConnectionFailsWhenClowderHostEmpty(t *testing.T) {
	restoreClowder(t)
	t.Setenv("ACG_CONFIG", "clowder.json")
	original := LoadedConfig
	t.Cleanup(func() {
		LoadedConfig = original
	})

	LoadedConfig = Configuration{Loaded: true, Database: Database{Host: ""}}
	connect, err := DatabaseConnection()
	assert.False(t, connect)
	require.EqualError(t, err, "database host is empty and Clowder is enabled")
}

func TestLoadClowderDatabase(t *testing.T) {
	restoreClowder(t)
	original := LoadedConfig
	t.Cleanup(func() {
		LoadedConfig = original
	})

	ca := "rds-ca"
	redisHost := "redis.internal"
	clowder.LoadedConfig = &clowder.AppConfig{
		Database: &clowder.DatabaseConfig{
			Hostname: "db.internal",
			Port:     5432,
			Username: "app",
			Password: "secret",
			Name:     "postgres",
			RdsCa:    &ca,
		},
		InMemoryDb: &clowder.InMemoryDBConfig{
			Hostname: redisHost,
			Port:     6379,
		},
	}
	t.Setenv("ACG_CONFIG", "clowder.json")

	Load()

	got := Get()
	assert.Equal(t, "db.internal", got.Database.Host)
	assert.Equal(t, 5432, got.Database.Port)
	assert.Equal(t, "app", got.Database.User)
	assert.Equal(t, "secret", got.Database.Password)
	assert.Equal(t, "postgres", got.Database.Name)
	require.NotEmpty(t, got.Database.CACertPath)
	contents, err := os.ReadFile(got.Database.CACertPath)
	require.NoError(t, err)
	assert.Equal(t, ca, string(contents))
	assert.NotEqual(t, redisHost, got.Database.Host)
}

func restoreClowder(t *testing.T) {
	t.Helper()
	original := clowder.LoadedConfig
	value, present := os.LookupEnv("ACG_CONFIG")
	t.Cleanup(func() {
		clowder.LoadedConfig = original
		if present {
			_ = os.Setenv("ACG_CONFIG", value)
			return
		}
		_ = os.Unsetenv("ACG_CONFIG")
	})
	if present {
		require.NoError(t, os.Unsetenv("ACG_CONFIG"))
	}
}
