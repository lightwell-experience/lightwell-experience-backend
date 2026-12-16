package rbac

import (
	b64 "encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/rs/zerolog/log"
)

const (
	// RbacV1Access is the mock access-list path.
	RbacV1Access = "/api/rbac/v1/access/"
	// RbacV2Workspaces is the mock default-workspace path.
	RbacV2Workspaces = "/api/rbac/v2/workspaces/"
)

type rbacAccessRequest struct {
	Application string `query:"application"`
}

type rbacMeta struct {
	Count  int `json:"count"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

type rbacLinks struct {
	First *string `json:"first"`
	Last  *string `json:"last"`
}

type rbacData struct {
	Permission string `json:"permission,omitempty"`
}

type rbacAccessResponse struct {
	Meta  rbacMeta   `json:"meta"`
	Links rbacLinks  `json:"links,omitempty"`
	Data  []rbacData `json:"data"`
}

type commonError struct {
	Detail string `json:"detail"`
	Source string `json:"source"`
	Status string `json:"status"`
}

type rbacErrorResponse struct {
	Errors []commonError `json:"errors"`
}

// MockRbacV1Access serves content-sources permissions for the configured mock users.
func MockRbacV1Access(c echo.Context) error {
	var request rbacAccessRequest
	if err := c.Bind(&request); err != nil {
		return err
	}
	const header = "X-Rh-Identity"
	raw := c.Request().Header.Get(header)
	if raw == "" {
		return c.JSON(http.StatusBadRequest, fmt.Sprintf("'%s' header cannot be empty", header))
	}
	decoded, err := b64.StdEncoding.DecodeString(raw)
	if err != nil {
		return c.JSON(http.StatusBadRequest, fmt.Sprintf("'%s' wrong base64 format", header))
	}
	var id identity.XRHID
	if err := json.Unmarshal(decoded, &id); err != nil {
		return c.JSON(http.StatusBadRequest, fmt.Sprintf("'%s' wrong json format", header))
	}
	if id.Identity.OrgID == "" && id.Identity.Internal.OrgID != "" {
		id.Identity.OrgID = id.Identity.Internal.OrgID
	}

	link := c.Request().URL.Path + "?application=" + request.Application + "&offset=0&limit=1000"
	allAllowed := rbacAccessResponse{
		Meta:  rbacMeta{Count: 1, Limit: 1000},
		Links: rbacLinks{First: &link, Last: &link},
		Data:  []rbacData{{Permission: request.Application + ":*:*"}},
	}
	if request.Application != config.RBACApplication {
		return c.JSON(http.StatusOK, allAllowed)
	}

	empty := rbacAccessResponse{
		Meta:  rbacMeta{Count: 0, Limit: 1000},
		Links: rbacLinks{First: &link, Last: &link},
		Data:  []rbacData{},
	}
	readWrite := rbacAccessResponse{
		Meta:  rbacMeta{Count: 2, Limit: 1000},
		Links: rbacLinks{First: &link, Last: &link},
		Data: []rbacData{
			{Permission: "content-sources:*:read"},
			{Permission: "content-sources:*:write"},
			{Permission: "content-sources:repositories:read"},
			{Permission: "content-sources:repositories:write"},
		},
	}
	read := rbacAccessResponse{
		Meta:  rbacMeta{Count: 2, Limit: 1000},
		Links: rbacLinks{First: &link, Last: &link},
		Data: []rbacData{
			{Permission: "content-sources:*:read"},
			{Permission: "content-sources:repositories:read"},
		},
	}
	denied := rbacErrorResponse{Errors: []commonError{{
		Detail: "No data found for principal.",
		Source: "detail",
		Status: "400",
	}}}

	username := ""
	if id.Identity.User != nil {
		username = id.Identity.User.Username
	} else if id.Identity.ServiceAccount != nil {
		username = id.Identity.ServiceAccount.Username
	}
	mocks := config.Get().Mocks.Rbac
	switch {
	case slices.Contains(mocks.UserReadWrite, username):
		return c.JSON(http.StatusOK, readWrite)
	case slices.Contains(mocks.UserRead, username):
		return c.JSON(http.StatusOK, read)
	case slices.Contains(mocks.UserNoPermissions, username):
		return c.JSON(http.StatusOK, empty)
	default:
		log.Debug().Msg("returning error response")
		return c.JSON(http.StatusBadRequest, denied)
	}
}

// MockRbacV2Workspaces returns one default workspace.
func MockRbacV2Workspaces(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{
		"data": []map[string]string{{"id": "test-workspace-123"}},
	})
}
