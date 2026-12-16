package middleware

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/rs/zerolog/log"
)

// AccessLog writes one line for each request except liveness and metrics probes.
func AccessLog(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if skipAccessLog(c.Request().URL.Path) {
			return next(c)
		}
		start := time.Now()
		err := next(c)
		status := c.Response().Status
		if he, ok := err.(*echo.HTTPError); ok {
			status = he.Code
		}
		if status == 0 {
			if err != nil {
				status = http.StatusInternalServerError
			} else {
				status = http.StatusOK
			}
		}
		reqID, _ := c.Request().Context().Value(config.ContextRequestIDKey{}).(string)
		event := log.Info().
			Str("request_id", reqID).
			Str("method", c.Request().Method).
			Str("path", c.Request().URL.Path).
			Int("status", status).
			Dur("latency", time.Since(start))
		if err != nil {
			event = event.Err(err)
		}
		event.Msg("request")
		return err
	}
}

func skipAccessLog(path string) bool {
	switch path {
	case "/ping", "/ping/", "/metrics", "/metrics/":
		return true
	default:
		return false
	}
}
