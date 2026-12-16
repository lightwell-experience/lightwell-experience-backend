package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	ce "github.com/lightwell-experience/lightwell-experience-backend/pkg/errors"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/stretchr/testify/assert"
)

func TestEnforceOrgId(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true, API: config.API{Path: config.DefaultAPIPath}}

	for _, org := range []string{config.RedHatOrg, config.CommunityOrg, config.LightwellOrg} {
		code := callWithOrg(t, org)
		assert.Equal(t, http.StatusForbidden, code, org)
	}
	assert.Equal(t, http.StatusOK, callWithOrg(t, config.LightwellDemoOrg))
	assert.Equal(t, http.StatusOK, callWithOrg(t, "42"))
}

func callWithOrg(t *testing.T, org string) int {
	t.Helper()
	e := echo.New()
	e.HTTPErrorHandler = ce.HTTPErrorHandler
	req := httptest.NewRequest(http.MethodGet, "/api/lightwell-next/v1.0/features/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetRequest(req.WithContext(identity.WithIdentity(req.Context(), identity.XRHID{Identity: identity.Identity{
		OrgID:    org,
		Internal: identity.Internal{OrgID: org},
		Type:     "User",
	}})))
	handler := EnforceOrgId(func(echo.Context) error { return c.JSON(http.StatusOK, map[string]string{"ok": "yes"}) })
	_ = handler(c)
	return rec.Code
}
