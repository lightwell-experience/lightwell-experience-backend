package middleware

import (
	"strings"

	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	handlerutils "github.com/lightwell-experience/lightwell-experience-backend/pkg/handler/utils"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/rbac"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/rs/zerolog"
)

const identityHeader = "X-Rh-Identity"

// Rbac is the RBAC-or-Kessel permission check.
type Rbac struct {
	Skipper        echo_middleware.Skipper
	RbacClient     rbac.ClientWrapper
	KesselClient   rbac.ClientWrapper
	PermissionsMap *rbac.PermissionsMap
}

// NewRbac requires an RBAC client and a permission map.
// A nil Kessel client denies callers who match features.kessel instead of falling through to RBAC.
func NewRbac(rbacConfig Rbac) echo.MiddlewareFunc {
	if rbacConfig.PermissionsMap == nil {
		panic("PermissionsMap cannot be nil")
	}
	if rbacConfig.RbacClient == nil {
		panic("client cannot be nil")
	}
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			logger := zerolog.Ctx(c.Request().Context())
			if rbacConfig.Skipper != nil && rbacConfig.Skipper(c) {
				return next(c)
			}
			path := resourcePath(c)
			if path == "" {
				return echo.ErrBadRequest
			}
			method := c.Request().Method
			resource, verb, err := rbacConfig.PermissionsMap.Permission(method, path)
			if err != nil {
				logger.Debug().Err(err).Msgf("No mapping found for method=%s path=%s", method, path)
				return echo.ErrNotFound
			}
			if c.Request().Header.Get(identityHeader) == "" {
				logger.Debug().Msg("x-rh-identity is required")
				return echo.ErrUnauthorized
			}

			var allowed bool
			if config.FeatureAccessible(c.Request().Context(), config.Get().Features.Kessel) {
				if rbacConfig.KesselClient == nil {
					logger.Error().Msg("kessel is required for this caller but the client is not configured")
					return echo.ErrUnauthorized
				}
				allowed, err = rbacConfig.KesselClient.Allowed(c.Request().Context(), resource, verb)
			} else {
				allowed, err = rbacConfig.RbacClient.Allowed(c.Request().Context(), resource, verb)
			}

			orgID := identity.GetIdentity(c.Request().Context()).Identity.Internal.OrgID
			if err != nil {
				logger.Error().Err(err).Str("org_id", orgID).Str("resource", string(resource)).Str("verb", string(verb)).Msg("error checking permissions")
				return echo.ErrUnauthorized
			}
			if !allowed {
				logger.Warn().Str("org_id", orgID).Str("resource", string(resource)).Str("verb", string(verb)).Msg("request not allowed")
				return echo.ErrUnauthorized
			}
			return next(c)
		}
	}
}

func resourcePath(c echo.Context) string {
	path := matchedRoute(c)
	if path == "" {
		return ""
	}
	parts := handlerutils.NewPathWithString(path).RemovePrefixes(config.Get().API.Path)
	return strings.Join(parts, "/")
}
