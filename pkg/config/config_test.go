package config

import (
	"context"
	"os"
	"strings"
	"testing"

	clowder "github.com/redhatinsights/app-common-go/pkg/api/v1"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/spf13/viper"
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
	redisUser := "redis-user"
	redisPass := "redis-pass"
	ssl := true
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
			Username: &redisUser,
			Password: &redisPass,
			SslMode:  &ssl,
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
	assert.Equal(t, redisHost, got.Clients.Redis.Host)
	assert.Equal(t, 6379, got.Clients.Redis.Port)
	assert.Equal(t, redisUser, got.Clients.Redis.Username)
	assert.Equal(t, redisPass, got.Clients.Redis.Password)
	assert.True(t, got.Clients.Redis.SslMode)
	assert.False(t, got.Clients.Redis.TLS.Enabled)
	assert.True(t, got.Clients.Redis.TLSEnabled())
	assert.Empty(t, got.Clients.RbacBaseURL)
	assert.Nil(t, got.Features.Lightwell.Accounts)
	assert.Nil(t, got.Features.Lightwell.Organizations)
	assert.Nil(t, got.Features.Lightwell.Users)
	assert.Nil(t, got.Options.FeatureFilter)
}

func TestLoadClowderCloudwatch(t *testing.T) {
	restoreClowder(t)
	original := LoadedConfig
	t.Cleanup(func() { LoadedConfig = original })
	t.Setenv("ACG_CONFIG", "clowder.json")
	t.Setenv("CLOUDWATCH_STREAM", "worker-pod")
	t.Setenv("CLOUDWATCH_SESSION", "test-session")
	clowder.LoadedConfig = &clowder.AppConfig{Logging: clowder.LoggingConfig{
		Cloudwatch: &clowder.CloudWatchConfig{Region: "us-east-1", LogGroup: "test-group", AccessKeyId: "test-key", SecretAccessKey: "test-secret"},
	}}

	Load()

	assert.Equal(t, Cloudwatch{Region: "us-east-1", Group: "test-group", Key: "test-key", Secret: "test-secret", Stream: "worker-pod", Session: "test-session"}, Get().Cloudwatch)
}

func restoreClowder(t *testing.T) {
	t.Helper()
	original := clowder.LoadedConfig
	endpoints := clowder.DependencyEndpointsV2
	value, present := os.LookupEnv("ACG_CONFIG")
	t.Cleanup(func() {
		clowder.LoadedConfig = original
		clowder.DependencyEndpointsV2 = endpoints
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

func TestLoadClowderRbacEndpoint(t *testing.T) {
	restoreClowder(t)
	original := LoadedConfig
	t.Cleanup(func() { LoadedConfig = original })

	ca := "/var/ca.pem"
	clowder.LoadedConfig = &clowder.AppConfig{}
	clowder.DependencyEndpointsV2 = map[string]map[string]clowder.DependencyEndpointV2{
		"rbac": {
			"service": {
				Uri:           "https://rbac.svc:8000/",
				Authenticated: true,
				CaCertificate: &ca,
			},
		},
	}
	t.Setenv("ACG_CONFIG", "clowder.json")

	Load()

	got := Get()
	assert.Equal(t, "https://rbac.svc:8000/api/rbac/v1", got.Clients.RbacBaseURL)
	assert.Equal(t, ca, got.Clients.RbacCACertPath)
	assert.True(t, got.Clients.RbacAuthenticated)
}

func TestFeatureAccessible(t *testing.T) {
	orgs := []string{"42"}
	users := []string{"alice"}
	accounts := []string{"acct"}
	ctx := identity.WithIdentity(context.Background(), identity.XRHID{Identity: identity.Identity{
		AccountNumber: "acct",
		OrgID:         "42",
		Type:          "User",
		User:          &identity.User{Username: "alice"},
	}})
	service := identity.WithIdentity(context.Background(), identity.XRHID{Identity: identity.Identity{
		OrgID:          "7",
		Type:           "ServiceAccount",
		ServiceAccount: &identity.ServiceAccount{Username: "sa"},
	}})

	assert.False(t, FeatureAccessible(ctx, Feature{}))
	assert.True(t, FeatureAccessible(ctx, Feature{Enabled: true}))
	assert.True(t, FeatureAccessible(ctx, Feature{Enabled: true, Organizations: &orgs}))
	assert.False(t, FeatureAccessible(service, Feature{Enabled: true, Organizations: &orgs}))
	assert.True(t, FeatureAccessible(ctx, Feature{Enabled: true, Users: &users}))
	assert.True(t, FeatureAccessible(ctx, Feature{Enabled: true, Accounts: &accounts}))
	assert.True(t, FeatureAccessible(service, Feature{Enabled: true, Users: &[]string{"sa"}}))
}

func TestClusterConfigShape(t *testing.T) {
	v := viper.New()
	v.SetConfigType("yaml")
	require.NoError(t, v.ReadConfig(strings.NewReader(`
clients:
  rbac_base_url: https://rbac.example/api/rbac/v1
  rbac:
    clusters:
      stage:
        url: https://rbac-stage.example
        ca_cert_path: /ca.pem
        authenticated: true
  kessel:
    server: inventory:9000
    clusters:
      stage:
        server: inventory-stage:9000
`)))
	var cfg Configuration
	require.NoError(t, v.Unmarshal(&cfg))

	cluster, ok := cfg.Clients.LookupRbacCluster("stage")
	require.True(t, ok)
	assert.Equal(t, "https://rbac-stage.example", cluster.URL)
	assert.Equal(t, "/ca.pem", cluster.CACertPath)
	assert.True(t, cluster.Authenticated)
	_, ok = cfg.Clients.LookupRbacCluster("missing")
	assert.False(t, ok)

	server, ok := cfg.Clients.KesselInventoryServer("")
	require.True(t, ok)
	assert.Equal(t, "inventory:9000", server)
	server, ok = cfg.Clients.KesselInventoryServer("stage")
	require.True(t, ok)
	assert.Equal(t, "inventory-stage:9000", server)
}
