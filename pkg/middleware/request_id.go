package middleware

import (
	"context"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
)

// AddRequestID stores the incoming request id, or a new one, on the context and the response.
func AddRequestID(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		reqID := c.Request().Header.Get(config.HeaderRequestId)
		if reqID == "" {
			reqID = uuid.NewString()
		}
		c.Response().Header().Set(config.HeaderRequestId, reqID)
		ctx := context.WithValue(c.Request().Context(), config.ContextRequestIDKey{}, reqID)
		c.SetRequest(c.Request().WithContext(ctx))
		return next(c)
	}
}
