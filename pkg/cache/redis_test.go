package cache

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func useRedisConfig(t *testing.T, redis config.Redis) {
	t.Helper()
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{
		Loaded:  true,
		Clients: config.Clients{Redis: redis},
	}
}

func TestRedisNoOpWhenHostEmpty(t *testing.T) {
	useRedisConfig(t, config.Redis{TLS: config.RedisTLS{Enabled: true}})
	_, ok := Initialize().(*NoOp)
	assert.True(t, ok)
	_, ok = InitializeTerms().(*NoOp)
	assert.True(t, ok)
}

func TestRedisPlaintextWhenTLSDisabled(t *testing.T) {
	useRedisConfig(t, config.Redis{
		Host: "redis.internal",
		Port: 6379,
		TLS:  config.RedisTLS{Enabled: false, CACertPath: "/tmp/unused.pem"},
	})
	opts, err := redisOptions()
	require.NoError(t, err)
	assert.Equal(t, "redis.internal:6379", opts.Addr)
	assert.Nil(t, opts.TLSConfig)
}

func TestRedisTLS12(t *testing.T) {
	cases := []struct {
		name    string
		sslMode bool
		enabled bool
	}{
		{name: "sslMode", sslMode: true},
		{name: "tls.enabled", enabled: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useRedisConfig(t, config.Redis{
				Host:    "redis.internal",
				Port:    6379,
				SslMode: tc.sslMode,
				TLS:     config.RedisTLS{Enabled: tc.enabled},
			})
			opts, err := redisOptions()
			require.NoError(t, err)
			require.NotNil(t, opts.TLSConfig)
			assert.Equal(t, uint16(tls.VersionTLS12), opts.TLSConfig.MinVersion)
			assert.Equal(t, "redis.internal", opts.TLSConfig.ServerName)
			system, err := x509.SystemCertPool()
			require.NoError(t, err)
			assert.True(t, system.Equal(opts.TLSConfig.RootCAs))
		})
	}
}

func TestRedisTLSUsesConfiguredCA(t *testing.T) {
	path, ca, caKey := writeCertPEM(t)
	useRedisConfig(t, config.Redis{
		Host: "redis.internal",
		Port: 6379,
		TLS:  config.RedisTLS{Enabled: true, CACertPath: path},
	})
	opts, err := redisOptions()
	require.NoError(t, err)
	require.NotNil(t, opts.TLSConfig)
	assert.Equal(t, uint16(tls.VersionTLS12), opts.TLSConfig.MinVersion)
	system, err := x509.SystemCertPool()
	require.NoError(t, err)
	assert.False(t, system.Equal(opts.TLSConfig.RootCAs))

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	leafTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "redis.internal"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{"redis.internal"},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTemplate, ca, &leafKey.PublicKey, caKey)
	require.NoError(t, err)
	leaf, err := x509.ParseCertificate(leafDER)
	require.NoError(t, err)
	_, err = leaf.Verify(x509.VerifyOptions{DNSName: "redis.internal", Roots: opts.TLSConfig.RootCAs})
	require.NoError(t, err)
}

func TestAccessListKeyIncludesOrgAndRBACURL(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true}
	config.LoadedConfig.Clients.RbacBaseURL = "https://rbac-a.example/api/rbac/v1"
	ctx := identity.WithIdentity(context.Background(), identity.XRHID{Identity: identity.Identity{
		OrgID: "42",
		User:  &identity.User{Username: "alice"},
	}})
	key := authKey(ctx)
	assert.Contains(t, key, "42")
	assert.Contains(t, key, "https://rbac-a.example/api/rbac/v1")
	assert.Contains(t, key, "alice")

	config.LoadedConfig.Clients.RbacBaseURL = "https://rbac-b.example/api/rbac/v1"
	assert.NotEqual(t, key, authKey(ctx))

	other := identity.WithIdentity(context.Background(), identity.XRHID{Identity: identity.Identity{
		OrgID: "99",
		User:  &identity.User{Username: "alice"},
	}})
	assert.NotEqual(t, key, authKey(other))
	assert.Equal(t, "feature-status:42", featureStatusKey("42"))
}

func writeCertPEM(t *testing.T) (string, *x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "redis-test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	parsed, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	path := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(path, pemBytes, 0o600))
	return path, parsed, key
}
