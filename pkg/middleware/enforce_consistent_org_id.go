package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	ce "github.com/lightwell-experience/lightwell-experience-backend/pkg/errors"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/rs/zerolog/log"
)

func extractOrgIDs(response map[string]any) []string {
	var orgIDs []string
	if orgID, ok := response["org_id"].(string); ok && orgID != "" {
		orgIDs = append(orgIDs, orgID)
	}
	data, exists := response["data"]
	if !exists {
		return orgIDs
	}
	switch dataValue := data.(type) {
	case []any:
		for _, item := range dataValue {
			itemMap, ok := item.(map[string]any)
			if !ok {
				continue
			}
			orgID, ok := itemMap["org_id"].(string)
			if ok && orgID != "" {
				orgIDs = append(orgIDs, orgID)
			}
		}
	case map[string]any:
		orgID, ok := dataValue["org_id"].(string)
		if ok && orgID != "" {
			orgIDs = append(orgIDs, orgID)
		}
	}
	return orgIDs
}

func sharedCatalogOrg(orgID string) bool {
	switch orgID {
	case config.RedHatOrg, config.CommunityOrg, config.LightwellOrg, config.LightwellDemoOrg:
		return true
	default:
		return false
	}
}

// EnforceConsistentOrgId rejects a response org that is neither the caller nor a shared catalog org.
// Response orgs -1, -2, -3, and -4 are allowed. Caller org -1, -2, and -3 are rejected earlier by EnforceOrgId.
func EnforceConsistentOrgId(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if SkipMiddleware(c) {
			return next(c)
		}
		id := identity.GetIdentity(c.Request().Context())
		orgID := id.Identity.Internal.OrgID
		accountID := id.Identity.AccountNumber
		if orgID == "" {
			return ce.NewErrorResponse(http.StatusBadRequest, "Missing org ID", "Organization ID is required")
		}

		rec := httptest.NewRecorder()
		original := c.Response()
		c.SetResponse(echo.NewResponse(rec, c.Echo()))
		err := next(c)
		if err != nil {
			c.SetResponse(original)
			return err
		}
		if rec.Code == http.StatusOK && rec.Body.Len() != 0 {
			var response map[string]any
			if jsonErr := json.Unmarshal(rec.Body.Bytes(), &response); jsonErr != nil {
				log.Warn().Err(jsonErr).Msg("Failed to parse response JSON for org_id validation")
			} else {
				for _, responseOrgID := range extractOrgIDs(response) {
					if responseOrgID != orgID && !sharedCatalogOrg(responseOrgID) {
						log.Error().Str("user_org_id", orgID).Str("response_org_id", responseOrgID).Str("account_id", accountID).Msg("Org ID mismatch")
						c.SetResponse(original)
						return ce.NewErrorResponse(http.StatusInternalServerError, "Organization ID mismatch", "Response organization ID does not match user organization ID")
					}
				}
			}
		}
		c.SetResponse(original)
		for key, values := range rec.Header() {
			for _, value := range values {
				c.Response().Header().Set(key, value)
			}
		}
		c.Response().WriteHeader(rec.Code)
		_, err = c.Response().Write(rec.Body.Bytes())
		return err
	}
}
