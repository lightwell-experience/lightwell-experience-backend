package feature_service_client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/cache"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewFeatureServiceClientDisabled(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true}
	assert.Nil(t, NewFeatureServiceClient())

	config.LoadedConfig.Clients.FeatureService.Server = "https://features.example"
	assert.Nil(t, NewFeatureServiceClient())

	config.LoadedConfig.Clients.FeatureService.ClientCertPath = "/no/such/cert"
	config.LoadedConfig.Clients.FeatureService.ClientKeyPath = "/no/such/key"
	assert.Nil(t, NewFeatureServiceClient())
}

func TestListFeaturesUsesV1(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1", r.URL.Path)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"features":[{"name":"feature1"},{"name":"feature2"}]}`))
	}))
	t.Cleanup(server.Close)

	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true}
	config.LoadedConfig.Clients.FeatureService.Server = server.URL

	client := featureServiceImpl{client: http.Client{}, cache: cache.NewNoOpCache()}
	features, status, err := client.ListFeatures(context.Background())
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, FeaturesResponse{Features: []Feature{{Name: "feature1"}, {Name: "feature2"}}}, features)
}

func TestGetFeatureStatusUsesV2(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/featureStatus", r.URL.Path)
		assert.Equal(t, "accountId=123", r.URL.RawQuery)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"features":[{"name":"feature1"}]}`))
	}))
	t.Cleanup(server.Close)

	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true}
	config.LoadedConfig.Clients.FeatureService.Server = server.URL

	client := featureServiceImpl{client: http.Client{}, cache: cache.NewNoOpCache()}
	status, code, err := client.GetFeatureStatusByOrgID(context.Background(), "123")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, api.FeatureStatus{OrgID: "123", FeatureList: []string{"feature1"}}, status)
}

type memoryCache struct {
	*cache.NoOp
	status *api.FeatureStatus
}

func (m *memoryCache) GetFeatureStatus(context.Context, string) (*api.FeatureStatus, error) {
	if m.status == nil {
		return nil, cache.ErrNotFound
	}
	return m.status, nil
}

func (m *memoryCache) SetFeatureStatus(_ context.Context, orgID string, status api.FeatureStatus) error {
	m.status = &status
	m.status.OrgID = orgID
	return nil
}

func TestGetEntitledFeaturesCachesByOrg(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/featureStatus", r.URL.Path)
		assert.Contains(t, r.URL.RawQuery, "accountId=123")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"features":[{"name":"feature1"}]}`))
	}))
	t.Cleanup(server.Close)

	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true}
	config.LoadedConfig.Clients.FeatureService.Server = server.URL

	mem := &memoryCache{NoOp: cache.NewNoOpCache()}
	client := featureServiceImpl{client: http.Client{}, cache: mem}
	got, err := client.GetEntitledFeatures(context.Background(), "123")
	require.NoError(t, err)
	assert.Equal(t, []string{"RHEL-OS-x86_64", "lightwell-network-demo", "feature1"}, got)
	require.NotNil(t, mem.status)
	assert.Equal(t, "123", mem.status.OrgID)

	config.LoadedConfig.Clients.FeatureService.Server = "https://features.example/down"
	got, err = client.GetEntitledFeatures(context.Background(), "123")
	require.NoError(t, err)
	assert.Equal(t, []string{"RHEL-OS-x86_64", "lightwell-network-demo", "feature1"}, got)
}
