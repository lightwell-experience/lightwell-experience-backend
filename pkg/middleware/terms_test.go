package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/feature_service_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	ce "github.com/lightwell-experience/lightwell-experience-backend/pkg/errors"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeFeatures struct {
	names []string
}

func (f fakeFeatures) ListFeatures(context.Context) (feature_service_client.FeaturesResponse, int, error) {
	return feature_service_client.FeaturesResponse{}, http.StatusOK, nil
}

func (f fakeFeatures) GetFeatureStatusByOrgID(context.Context, string) (api.FeatureStatus, int, error) {
	return api.FeatureStatus{}, http.StatusOK, nil
}

func (f fakeFeatures) GetEntitledFeatures(context.Context, string) ([]string, error) {
	return f.names, nil
}

type fakeTerms struct {
	events []string
}

func (f fakeTerms) IsTermsAcceptanceRequired(context.Context, string) (bool, error) {
	return len(f.events) > 0, nil
}

func (f fakeTerms) GetRequiredEvents(context.Context, string) ([]string, error) {
	return f.events, nil
}

func TestRequireTermsAcceptance(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{
		Loaded: true,
		Features: config.FeatureSet{
			LightwellTerms: config.Feature{Enabled: true},
		},
		Clients: config.Clients{
			TermsService: config.TermsService{
				EventFeatureMap: "network:lightwell-network-demo",
			},
		},
	}
	features := fakeFeatures{names: []string{"lightwell-network-demo"}}
	terms := fakeTerms{events: []string{"network"}}

	err := callTerms(t, terms, features)
	var response ce.ErrorResponse
	require.ErrorAs(t, err, &response)
	assert.Equal(t, http.StatusPreconditionRequired, ce.ResponseCode(response))
	assert.Contains(t, response.Error(), "Terms acceptance required")

	err = callTerms(t, fakeTerms{}, features)
	assert.NoError(t, err)
}

func callTerms(t *testing.T, terms fakeTerms, features fakeFeatures) error {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/items", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetRequest(req.WithContext(identity.WithIdentity(req.Context(), identity.XRHID{Identity: identity.Identity{
		OrgID:    "42",
		Internal: identity.Internal{OrgID: "42"},
		Type:     "User",
		User:     &identity.User{Username: "alice"},
	}})))
	handler := RequireTermsAcceptance(terms, features)(func(echo.Context) error { return c.NoContent(http.StatusOK) })
	return handler(c)
}
