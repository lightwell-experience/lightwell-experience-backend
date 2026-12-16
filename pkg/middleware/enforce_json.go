package middleware

import (
	"mime"
	"net/http"

	"github.com/labstack/echo/v4"
	ce "github.com/lightwell-experience/lightwell-experience-backend/pkg/errors"
)

const jsonMimeType = "application/json"

func enforceJSONContentTypeSkipper(c echo.Context) bool {
	contentType := c.Request().Header.Get("Content-Type")
	if contentType != "" {
		mediatype, _, err := mime.ParseMediaType(contentType)
		if err != nil {
			return false
		}
		return c.Request().Body == http.NoBody || mediatype == "multipart/form-data" || mediatype == "application/x-www-form-urlencoded"
	}
	return c.Request().Body == http.NoBody
}

// EnforceJSONContentType requires application/json when the request has a body.
func EnforceJSONContentType(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if enforceJSONContentTypeSkipper(c) {
			return next(c)
		}
		mediatype, _, err := mime.ParseMediaType(c.Request().Header.Get("Content-Type"))
		if err != nil {
			c.Error(ce.NewErrorResponse(http.StatusUnsupportedMediaType, "Error parsing content type", err.Error()))
			return nil
		}
		if mediatype != jsonMimeType {
			c.Error(ce.NewErrorResponse(http.StatusUnsupportedMediaType, "Incorrect content type", "Content-Type must be application/json"))
			return nil
		}
		return next(c)
	}
}
