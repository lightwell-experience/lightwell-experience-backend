package router

import (
	"time"

	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/errors"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/handler"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/instrumentation"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/middleware"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/rbac"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/rs/zerolog/log"
)

func ConfigureEcho() *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = errors.HTTPErrorHandler
	e.Use(echo_middleware.Recover())
	e.Use(middleware.AddRequestID)
	e.Use(middleware.AccessLog)
	e.Use(middleware.EnforceJSONContentType)
	e.Use(middleware.WrapMiddlewareWithSkipper(identity.EnforceIdentity, middleware.SkipMiddleware))
	e.Use(middleware.EnforceOrgId)
	e.Use(middleware.EnforceConsistentOrgId)
	clients.Configure()
	if rbacMiddleware := newRbacMiddleware(); rbacMiddleware != nil {
		e.Use(rbacMiddleware)
	}

	handler.RegisterPing(e)
	handler.RegisterOpenAPI(e)
	handler.RegisterRoutes(e)
	return e
}

func ConfigureEchoWithMetrics(metrics *instrumentation.Metrics) *echo.Echo {
	e := ConfigureEcho()
	e.Use(middleware.MetricsMiddleware(metrics))
	return e
}

func newRbacMiddleware() echo.MiddlewareFunc {
	cfg := config.Get()
	if cfg.Clients.RbacBaseURL == "" {
		log.Info().Msg("RBAC client disabled: URL is empty")
		return nil
	}
	timeout := time.Duration(cfg.Clients.RbacTimeout) * time.Second
	rbacClient, err := rbac.NewClientWrapperImpl(cfg.Clients.RbacBaseURL, timeout)
	if err != nil {
		log.Error().Err(err).Msg("RBAC client disabled")
		return nil
	}
	return middleware.NewRbac(middleware.Rbac{
		Skipper:        middleware.SkipMiddleware,
		PermissionsMap: rbac.ServicePermissions,
		RbacClient:     rbacClient,
		KesselClient:   newKesselClient(cfg),
	})
}

func newKesselClient(cfg *config.Configuration) rbac.ClientWrapper {
	if cfg.Clients.RbacBaseURL == "" || !cfg.Features.Kessel.Enabled || cfg.Clients.Kessel.Server == "" {
		log.Info().Msg("Kessel client disabled")
		return nil
	}
	client, err := rbac.NewKesselClientWrapper()
	if err != nil {
		log.Error().Err(err).Msg("Kessel client disabled")
		return nil
	}
	return client
}
