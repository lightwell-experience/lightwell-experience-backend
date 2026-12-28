package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
)

const fullAPIPrefix = config.APIRootPath

// Lightwell Experience API
//
// @title Lightwell Experience API
// @version 1.0
// @description API for the Lightwell Experience backend.
// @license.name Apache 2.0
// @license.url https://www.apache.org/licenses/LICENSE-2.0
// @BasePath /api/lightwell/v1.0

// PingResponse is the body returned by liveness and status routes.
type PingResponse struct {
	Message string `json:"message" example:"pong"`
}

func RegisterPing(engine *echo.Echo) {
	engine.GET("/ping", ping)
	engine.GET("/ping/", ping)
	engine.GET(fullAPIPrefix+"/status", status)
}

func RegisterOpenAPI(engine *echo.Echo) {
	engine.GET(fullAPIPrefix+"/openapi.json", openapi)
}

func ping(c echo.Context) error {
	return writePing(c)
}

// status godoc
// @Summary Service status
// @Description Reports that the API process is running.
// @Tags status
// @Produce json
// @Success 200 {object} PingResponse
// @Router /status [get]
func status(c echo.Context) error {
	return writePing(c)
}

// openapi godoc
// @Summary OpenAPI document
// @Description OpenAPI 3 document for this service.
// @Tags openapi
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /openapi.json [get]
func openapi(c echo.Context) error {
	data, err := api.Openapi()
	if err != nil {
		return err
	}
	return c.JSONBlob(http.StatusOK, data)
}

func writePing(c echo.Context) error {
	return c.JSON(http.StatusOK, PingResponse{Message: "pong"})
}
