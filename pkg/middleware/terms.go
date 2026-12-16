package middleware

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/feature_service_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/terms_service_client"
	ce "github.com/lightwell-experience/lightwell-experience-backend/pkg/errors"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/terms"
)

// RequireTermsAcceptance returns 428 when a required terms event is still outstanding.
// It is not attached to ping, status, openapi, or GET /features/. Package and advisory
// routes, which do not exist yet, are the callers.
func RequireTermsAcceptance(tsClient terms_service_client.TermsServiceClient, fsClient feature_service_client.FeatureServiceClient) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if len(terms.RequiredEvents(c.Request().Context(), tsClient, fsClient)) > 0 {
				return ce.NewErrorResponse(
					http.StatusPreconditionRequired,
					"Terms acceptance required",
					"You must accept the Lightwell terms of use before accessing this resource. Visit https://console.redhat.com/lightwell to accept.",
				)
			}
			return next(c)
		}
	}
}
