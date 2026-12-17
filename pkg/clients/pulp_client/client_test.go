package pulp_client

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindGenericDistributionByBasePath(t *testing.T) {
	var sawAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		require.True(t, ok)
		assert.Equal(t, "admin", user)
		assert.Equal(t, "password", pass)
		sawAuth = r.Header.Get("Authorization")
		assert.Equal(t, "/api/pulp/lightwell/api/v3/distributions/", r.URL.Path)
		assert.Equal(t, "java/remediated", r.URL.Query().Get("base_path"))
		assert.NotEmpty(t, r.Header.Get("Correlation-ID"))
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]string{{
				"name":       "java/remediated",
				"base_url":   "https://pulp.example/java/remediated/",
				"repository": "/pulp/api/v3/repositories/maven/maven/abc/",
			}},
		})
	}))
	t.Cleanup(server.Close)

	client := New("lightwell", server.URL, "admin", "password", server.Client())
	dist, err := client.FindGenericDistributionByBasePath(context.Background(), "java/remediated")
	require.NoError(t, err)
	require.NotNil(t, dist)
	assert.Equal(t, "https://pulp.example/java/remediated/", dist.BaseURL)
	assert.Equal(t, "/pulp/api/v3/repositories/maven/maven/abc/", dist.Repository)
	assert.True(t, len(sawAuth) > 0)
	assert.NotContains(t, sawAuth, "cert")
}

func TestFindGenericDistributionByBasePathEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _, ok := r.BasicAuth()
		assert.False(t, ok)
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}})
	}))
	t.Cleanup(server.Close)

	client := New("lightwell", server.URL, "", "", server.Client())
	dist, err := client.FindGenericDistributionByBasePath(context.Background(), "java/validated")
	require.NoError(t, err)
	assert.Nil(t, dist)
}

func TestFindGenericDistributionByBasePathHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	t.Cleanup(server.Close)

	client := New("lightwell", server.URL, "admin", "password", server.Client())
	_, err := client.FindGenericDistributionByBasePath(context.Background(), "java/validated")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")
}

func TestResolveRepositoryFromBasePathUsesRepository(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/pulp/lightwell/api/v3/distributions/", r.URL.Path)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]string{{
				"name":       "java/remediated",
				"base_url":   "https://pulp.example/java/remediated/",
				"repository": "/repos/maven/1/",
			}},
		})
	}))
	t.Cleanup(server.Close)

	client := New("lightwell", server.URL, "admin", "password", server.Client())
	href, err := client.ResolveRepositoryFromBasePath(context.Background(), "java/remediated")
	require.NoError(t, err)
	require.NotNil(t, href)
	assert.Equal(t, "/repos/maven/1/", *href)
}

func TestResolveRepositoryFromBasePathNameFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/pulp/public-lightwell-demo/api/v3/distributions/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{{
					"name":       "java/remediated",
					"base_url":   "https://pulp.example/java/remediated/",
					"repository": nil,
				}},
			})
		case "/api/pulp/public-lightwell-demo/api/v3/repositories/":
			assert.Equal(t, "java/remediated", r.URL.Query().Get("name"))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{{
					"pulp_href": "/repos/maven/by-name/",
				}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := New("public-lightwell-demo", server.URL, "admin", "password", server.Client())
	href, err := client.ResolveRepositoryFromBasePath(context.Background(), "java/remediated")
	require.NoError(t, err)
	require.NotNil(t, href)
	assert.Equal(t, "/repos/maven/by-name/", *href)
}

func TestResolveRepositoryFromBasePathNameFallbackMiss(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/pulp/lightwell/api/v3/distributions/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{{
					"name":       "java/remediated",
					"base_url":   "https://pulp.example/java/remediated/",
					"repository": "",
				}},
			})
		case "/api/pulp/lightwell/api/v3/repositories/":
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := New("lightwell", server.URL, "admin", "password", server.Client())
	href, err := client.ResolveRepositoryFromBasePath(context.Background(), "java/remediated")
	require.NoError(t, err)
	assert.Nil(t, href)
}

func TestResolveRepositoryFromBasePathMissingDistribution(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}})
	}))
	t.Cleanup(server.Close)

	client := New("lightwell", server.URL, "admin", "password", server.Client())
	_, err := client.ResolveRepositoryFromBasePath(context.Background(), "java/missing")
	require.ErrorIs(t, err, errDistributionNotFound)
}

func TestNewConfiguredBasicAuthSkipsClientCertificate(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{
		Loaded: true,
		Clients: config.Clients{
			Pulp: config.Pulp{
				Server:     "https://pulp.example",
				Username:   "admin",
				Password:   "password",
				ClientCert: "not-a-cert",
				ClientKey:  "not-a-key",
			},
		},
	}

	client, err := NewConfigured(config.LightwellDomainName)
	require.NoError(t, err)
	transport := httpTransport(t, client)
	assert.Empty(t, transport.TLSClientConfig.Certificates)
	assert.False(t, transport.TLSClientConfig.InsecureSkipVerify)

	config.LoadedConfig.Clients.Pulp.Username = ""
	_, err = NewConfigured(config.LightwellDomainName)
	require.Error(t, err)
}

func TestNewConfiguredLocalPulpSkipsVerifyWithoutCA(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{
		Loaded: true,
		Clients: config.Clients{
			Pulp: config.Pulp{
				Server:   "https://localhost:8443",
				Username: "admin",
				Password: "password",
			},
		},
	}

	client, err := NewConfigured(config.LightwellDomainName)
	require.NoError(t, err)
	transport := httpTransport(t, client)
	assert.True(t, transport.TLSClientConfig.InsecureSkipVerify)
	assert.Equal(t, uint16(tls.VersionTLS12), transport.TLSClientConfig.MinVersion)
}

func httpTransport(t *testing.T, client *pulpClient) *http.Transport {
	t.Helper()
	transport, ok := client.http.Transport.(*http.Transport)
	require.True(t, ok)
	return transport
}
