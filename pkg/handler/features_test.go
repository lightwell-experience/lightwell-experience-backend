package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/feature_service_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLightwellLensUsesEntitlement(t *testing.T) {
	previous := config.LoadedConfig
	previousClient := clients.FeatureService
	t.Cleanup(func() {
		config.LoadedConfig = previous
		clients.FeatureService = previousClient
	})
	entitled := []string{"feature-one", "feature-two"}
	config.LoadedConfig = config.Configuration{
		Loaded: true,
		Features: config.FeatureSet{
			LightwellLens: config.Feature{
				Enabled:       true,
				Organizations: &[]string{"configured-org"},
			},
			LightwellStoreUploads: config.Feature{
				Enabled:       true,
				Organizations: &[]string{"configured-org"},
			},
			LightwellLensInternalEntitledFeatures: &entitled,
		},
	}
	fake := &entitledClient{names: []string{"feature-two"}}
	clients.FeatureService = fake

	flags := callFeatures(t, identity.Identity{
		Type:  "User",
		OrgID: "feature-org",
		Internal: identity.Internal{
			OrgID: "feature-org",
		},
		User: &identity.User{Username: "user"},
	})
	assert.True(t, flags["lightwelllens"].Enabled)
	assert.True(t, flags["lightwelllens"].Accessible)
	assert.True(t, flags["lightwellstoreuploads"].Accessible)
	assert.Equal(t, "feature-org", fake.orgID)

	flags = callFeatures(t, identity.Identity{
		Type:  "User",
		OrgID: "configured-org",
		Internal: identity.Internal{
			OrgID: "configured-org",
		},
		User: &identity.User{Username: "user"},
	})
	assert.True(t, flags["lightwelllens"].Accessible)
	assert.Equal(t, "feature-org", fake.orgID)
}

func TestClearinghouseFlagsFollowCIDMapping(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true}
	config.LoadedConfig.Clients.Lightwell.ClearinghouseMapping = config.ParseClearinghouseMappings(
		`{"CID-00000": ["42"]}`,
		`{"CID-00000": ["alice"]}`,
	)

	flags := callFeatures(t, identity.Identity{
		Type: "User",
		Internal: identity.Internal{
			OrgID: "42",
		},
		User: &identity.User{Username: "alice"},
	})
	assert.True(t, flags["lightwellclearinghouse"].Enabled)
	assert.True(t, flags["lightwellclearinghouse"].Accessible)
	assert.True(t, flags["lightwellclearinghouseread"].Accessible)
	assert.True(t, flags["lightwellbeacon"].Accessible)

	flags = callFeatures(t, identity.Identity{
		Type: "User",
		Internal: identity.Internal{
			OrgID: "99",
		},
		User: &identity.User{Username: "alice"},
	})
	assert.False(t, flags["lightwellclearinghouse"].Accessible)
	assert.True(t, flags["lightwellbeacon"].Accessible)
}

type entitledClient struct {
	names []string
	orgID string
}

func (c *entitledClient) ListFeatures(context.Context) (feature_service_client.FeaturesResponse, int, error) {
	return feature_service_client.FeaturesResponse{}, http.StatusOK, nil
}

func (c *entitledClient) GetFeatureStatusByOrgID(context.Context, string) (api.FeatureStatus, int, error) {
	return api.FeatureStatus{}, http.StatusOK, nil
}

func (c *entitledClient) GetEntitledFeatures(_ context.Context, orgID string) ([]string, error) {
	c.orgID = orgID
	return c.names, nil
}

func callFeatures(t *testing.T, id identity.Identity) api.FeatureSet {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/lightwell-next/v1.0/features/", nil)
	req = req.WithContext(identity.WithIdentity(req.Context(), identity.XRHID{Identity: id}))
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	require.NoError(t, listFeatures(c))
	var flags api.FeatureSet
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &flags))
	return flags
}

func TestLightwellLensDeniesOnFeatureServiceError(t *testing.T) {
	previous := config.LoadedConfig
	previousClient := clients.FeatureService
	t.Cleanup(func() {
		config.LoadedConfig = previous
		clients.FeatureService = previousClient
	})
	entitled := []string{"feature-one"}
	config.LoadedConfig = config.Configuration{
		Loaded: true,
		Features: config.FeatureSet{
			LightwellLens:                         config.Feature{Enabled: true, Organizations: &[]string{"other"}},
			LightwellLensInternalEntitledFeatures: &entitled,
		},
	}
	clients.FeatureService = failingEntitlements{}

	flags := callFeatures(t, identity.Identity{
		Type:  "User",
		OrgID: "feature-org",
		User:  &identity.User{Username: "user"},
	})
	assert.False(t, flags["lightwelllens"].Accessible)
}

type failingEntitlements struct{}

func (failingEntitlements) ListFeatures(context.Context) (feature_service_client.FeaturesResponse, int, error) {
	return feature_service_client.FeaturesResponse{}, http.StatusOK, nil
}

func (failingEntitlements) GetFeatureStatusByOrgID(context.Context, string) (api.FeatureStatus, int, error) {
	return api.FeatureStatus{}, http.StatusOK, nil
}

func (failingEntitlements) GetEntitledFeatures(context.Context, string) ([]string, error) {
	return nil, fmt.Errorf("feature service unavailable")
}
