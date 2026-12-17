package router

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/handler"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/instrumentation"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/rbac"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPublicRoutesStayUpWithoutClients(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{
		Loaded: true,
		API:    config.API{Path: config.DefaultAPIPath},
	}

	e := ConfigureEchoWithMetrics(instrumentation.NewMetrics(prometheus.NewRegistry()))

	for _, path := range []string{
		"/ping",
		"/ping/",
		"/api/lightwell-next/v1.0/status",
		"/api/lightwell-next/v1.0/openapi.json",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code, path)
	}

	for _, path := range []string{
		"/api/lightwell-next/v1.0/features/",
		"/api/lightwell-next/v1.0/repositories/",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code, path)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/lightwell-next/v1.0/features/", nil)
	req.Header.Set("X-Rh-Identity", identityHeader(t, "12345", "alice"))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var flags api.FeatureSet
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &flags))
	keys := []string{
		"lightwell",
		"lightwellnotifications",
		"lightwelllens",
		"lightwellstoreuploads",
		"lightwellterms",
		"lightwelllenscoveragetracking",
		"kessel",
		"lightwellclearinghouse",
		"lightwellclearinghouseread",
		"lightwellbeacon",
	}
	require.Len(t, flags, len(keys))
	for _, key := range keys {
		flag, ok := flags[key]
		require.True(t, ok, key)
		assert.False(t, flag.Enabled)
		assert.False(t, flag.Accessible)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/lightwell-next/v1.0/repositories/", nil)
	req.Header.Set("X-Rh-Identity", identityHeader(t, "12345", "alice"))
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestFeaturesRouteUsesRepositoryRead(t *testing.T) {
	e := echo.New()
	handler.RegisterRoutes(e)
	resource, verb, err := rbac.ServicePermissions.Permission(http.MethodGet, "features")
	require.NoError(t, err)
	assert.Equal(t, rbac.ResourceRepositories, resource)
	assert.Equal(t, rbac.RbacVerbRead, verb)
}

func identityHeader(t *testing.T, org, username string) string {
	t.Helper()
	raw, err := json.Marshal(identity.XRHID{Identity: identity.Identity{
		OrgID:    org,
		Type:     "User",
		Internal: identity.Internal{OrgID: org},
		User:     &identity.User{Username: username, UserID: "u1"},
	}})
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(raw)
}
