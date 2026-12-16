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
	"github.com/stretchr/testify/require"
)

func TestEnforceConsistentOrgIdAllowsSpecialResponseOrgs(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true}

	for _, org := range []string{"42", config.RedHatOrg, config.CommunityOrg, config.LightwellOrg, config.LightwellDemoOrg} {
		code, err := respondWithOrg(t, "42", org)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, code, org)
	}
	_, err := respondWithOrg(t, "42", "999")
	var response ce.ErrorResponse
	require.ErrorAs(t, err, &response)
	assert.Equal(t, http.StatusInternalServerError, ce.ResponseCode(response))
}

func respondWithOrg(t *testing.T, caller, response string) (int, error) {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/items", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetRequest(req.WithContext(identity.WithIdentity(req.Context(), identity.XRHID{Identity: identity.Identity{
		OrgID:    caller,
		Internal: identity.Internal{OrgID: caller},
		Type:     "User",
	}})))
	handler := EnforceConsistentOrgId(func(echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"org_id": response})
	})
	err := handler(c)
	return rec.Code, err
}
