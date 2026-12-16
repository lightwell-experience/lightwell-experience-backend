package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/rbac"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/stretchr/testify/assert"
)

type recordingRBAC struct {
	called bool
	allow  bool
}

func (r *recordingRBAC) Allowed(context.Context, rbac.Resource, rbac.Verb) (bool, error) {
	r.called = true
	return r.allow, nil
}

func TestKesselFlagWithoutClientDenies(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{
		Loaded:   true,
		API:      config.API{Path: config.DefaultAPIPath},
		Features: config.FeatureSet{Kessel: config.Feature{Enabled: true}},
	}

	client := &recordingRBAC{allow: true}
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/lightwell-next/v1.0/features/", nil)
	req.Header.Set("X-Rh-Identity", "present")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetRequest(req.WithContext(identity.WithIdentity(req.Context(), identity.XRHID{Identity: identity.Identity{
		OrgID: "42", Type: "User", User: &identity.User{Username: "alice"},
	}})))
	c.SetPath("/api/lightwell-next/v1.0/features/")
	e.GET("/api/lightwell-next/v1.0/features/", func(echo.Context) error { return nil })

	permissions := rbac.NewPermissionsMap()
	permissions.Add(http.MethodGet, "features", rbac.ResourceRepositories, rbac.RbacVerbRead)
	handler := NewRbac(Rbac{RbacClient: client, PermissionsMap: permissions})(func(echo.Context) error { return c.NoContent(http.StatusOK) })
	err := handler(c)
	assert.ErrorIs(t, err, echo.ErrUnauthorized)
	assert.False(t, client.called)
}

func TestKesselDisabledUsesRBAC(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{
		Loaded:   true,
		API:      config.API{Path: config.DefaultAPIPath},
		Features: config.FeatureSet{Kessel: config.Feature{Enabled: true, Users: &[]string{"other"}}},
	}

	client := &recordingRBAC{allow: true}
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/lightwell-next/v1.0/features/", nil)
	req.Header.Set("X-Rh-Identity", "present")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetRequest(req.WithContext(identity.WithIdentity(req.Context(), identity.XRHID{Identity: identity.Identity{
		OrgID: "42", Type: "User", User: &identity.User{Username: "alice"},
	}})))
	c.SetPath("/api/lightwell-next/v1.0/features/")
	e.GET("/api/lightwell-next/v1.0/features/", func(echo.Context) error { return nil })

	permissions := rbac.NewPermissionsMap()
	permissions.Add(http.MethodGet, "features", rbac.ResourceRepositories, rbac.RbacVerbRead)
	handler := NewRbac(Rbac{RbacClient: client, PermissionsMap: permissions})(func(echo.Context) error { return c.NoContent(http.StatusOK) })
	err := handler(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, client.called)
}
