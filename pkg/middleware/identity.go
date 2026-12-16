package middleware

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	ce "github.com/lightwell-experience/lightwell-experience-backend/pkg/errors"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
)

// WrapMiddlewareWithSkipper adapts a net/http middleware and skips it when skip returns true.
func WrapMiddlewareWithSkipper(m func(http.Handler) http.Handler, skip echo_middleware.Skipper) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) (err error) {
			if skip != nil && skip(c) {
				return next(c)
			}
			m(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				c.SetRequest(r)
				c.SetResponse(echo.NewResponse(w, c.Echo()))
				identityHeader := c.Request().Header.Get("X-Rh-Identity")
				if identityHeader != "" {
					c.Response().Header().Set("X-Rh-Identity", identityHeader)
				}
				err = next(c)
			})).ServeHTTP(c.Response(), c.Request())
			return err
		}
	}
}

// SkipMiddleware skips identity and RBAC for ping, status, and openapi.
func SkipMiddleware(c echo.Context) bool {
	return skipAuth(requestPath(c))
}

func skipAuth(path string) bool {
	switch strings.TrimSuffix(path, "/") {
	case "/ping", "/status", "/openapi.json":
		return true
	default:
		return false
	}
}

func requestPath(c echo.Context) string {
	path := matchedRoute(c)
	if path == "" {
		return ""
	}
	root := config.Get().APIRoot()
	prefixLen := len(strings.Split(root, "/"))
	parts := strings.Split(path, "/")
	if len(parts) > prefixLen && strings.HasPrefix(path, root) {
		return "/" + strings.Join(parts[prefixLen:], "/")
	}
	return path
}

func matchedRoute(c echo.Context) string {
	path := c.Path()
	for _, route := range c.Echo().Routes() {
		if path == route.Path {
			return route.Path
		}
	}
	return ""
}

// EnforceOrgId rejects caller orgs -1, -2, and -3.
func EnforceOrgId(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		id := identity.GetIdentity(c.Request().Context())
		switch {
		case id.Identity.Internal.OrgID == config.RedHatOrg || id.Identity.OrgID == config.RedHatOrg:
			c.Error(ce.NewErrorResponse(http.StatusForbidden, "Invalid org ID", "Org ID cannot be -1"))
			return nil
		case id.Identity.Internal.OrgID == config.CommunityOrg || id.Identity.OrgID == config.CommunityOrg:
			c.Error(ce.NewErrorResponse(http.StatusForbidden, "Invalid org ID", "Org ID cannot be -2"))
			return nil
		case id.Identity.Internal.OrgID == config.LightwellOrg || id.Identity.OrgID == config.LightwellOrg:
			c.Error(ce.NewErrorResponse(http.StatusForbidden, "Invalid org ID", "Org ID cannot be -3"))
			return nil
		default:
			return next(c)
		}
	}
}
