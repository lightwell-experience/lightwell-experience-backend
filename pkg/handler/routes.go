package handler

import (
	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/rbac"
)

// RegisterRoutes registers the authenticated API routes.
// Terms middleware is exported for later package and advisory routes. It is not
// attached to ping, status, openapi, or GET /features/.
func RegisterRoutes(engine *echo.Echo) {
	group := engine.Group(fullAPIPrefix)
	RegisterFeaturesRoutes(group)
	RegisterRepositoryRoutes(group)
}

func addRepoRoute(e *echo.Group, method string, path string, h echo.HandlerFunc, verb rbac.Verb, m ...echo.MiddlewareFunc) {
	e.Add(method, path, h, m...)
	rbac.ServicePermissions.Add(method, path, rbac.ResourceRepositories, verb)
}
