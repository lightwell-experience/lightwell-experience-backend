package handler

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/feature_service_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/rbac"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/rs/zerolog/log"
)

// listFeatures godoc
// @Summary      List feature flags
// @Description  Returns the Lightwell flags and kessel for the caller. Each item is enabled and accessible. lightwelllens and lightwellstoreuploads also accept a Feature Service entitlement. lightwellclearinghouse follows the CID org mapping. lightwellclearinghouseread and lightwellbeacon follow the CID user mapping.
// @Tags         features
// @Produce      json
// @Success      200 {object} api.FeatureSet
// @Router       /features/ [get]
func listFeatures(c echo.Context) error {
	set := make(api.FeatureSet)
	elem := reflect.ValueOf(config.Get().Features)
	for i := 0; i < elem.NumField(); i++ {
		feature, ok := elem.Field(i).Interface().(config.Feature)
		if !ok {
			continue
		}
		name := strings.ToLower(elem.Type().Field(i).Name)
		accessible := config.FeatureAccessible(c.Request().Context(), feature)
		if supportsLightwellEntitlements(name) {
			accessible = lightwellLensFeatureAccessible(c.Request().Context(), feature, clients.FeatureService)
		}
		set[name] = api.Feature{
			Enabled:    feature.Enabled,
			Accessible: accessible,
		}
	}
	orgID, username := lightwellCaller(c.Request().Context())
	mapping := config.Get().Clients.Lightwell.ClearinghouseMapping
	write := mapping.HasOrg(orgID)
	read := mapping.HasUser(username)
	set["lightwellclearinghouse"] = api.Feature{Enabled: write, Accessible: write}
	set["lightwellclearinghouseread"] = api.Feature{Enabled: read, Accessible: read}
	set["lightwellbeacon"] = api.Feature{Enabled: read, Accessible: read}
	return c.JSON(http.StatusOK, set)
}

func lightwellCaller(ctx context.Context) (orgID, username string) {
	id := identity.GetIdentity(ctx)
	orgID = id.Identity.Internal.OrgID
	if id.Identity.User != nil && id.Identity.User.Username != "" {
		username = id.Identity.User.Username
	} else if id.Identity.ServiceAccount != nil {
		username = id.Identity.ServiceAccount.Username
	}
	return orgID, username
}

func supportsLightwellEntitlements(featureName string) bool {
	return featureName == "lightwelllens" || featureName == "lightwellstoreuploads"
}

func lightwellLensFeatureAccessible(ctx context.Context, feature config.Feature, fsClient feature_service_client.FeatureServiceClient) bool {
	if !feature.Enabled {
		return false
	}
	if config.FeatureAccessible(ctx, feature) {
		return true
	}
	entitledFeatures := config.Get().Features.LightwellLensInternalEntitledFeatures
	if entitledFeatures == nil {
		return false
	}
	xrhid := identity.GetIdentity(ctx)
	if fsClient == nil || xrhid.Identity.OrgID == "" {
		return false
	}
	features, err := fsClient.GetEntitledFeatures(ctx, xrhid.Identity.OrgID)
	if err != nil {
		log.Error().Err(err).Msg("error getting entitled features")
		return false
	}
	return containsAny(features, *entitledFeatures)
}

func containsAny(have, want []string) bool {
	for _, item := range have {
		if slices.Contains(want, item) {
			return true
		}
	}
	return false
}

// RegisterFeaturesRoutes maps GET /features/ to the repositories read permission.
func RegisterFeaturesRoutes(engine *echo.Group) {
	addRepoRoute(engine, http.MethodGet, "/features/", listFeatures, rbac.RbacVerbRead)
}
