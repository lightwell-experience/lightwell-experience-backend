package terms

import (
	"context"
	"slices"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/feature_service_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/terms_service_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/rs/zerolog/log"
)

func login(ctx context.Context) string {
	id := identity.GetIdentity(ctx)
	if id.Identity.User != nil && id.Identity.User.Username != "" {
		return id.Identity.User.Username
	}
	if id.Identity.ServiceAccount != nil {
		return id.Identity.ServiceAccount.Username
	}
	return ""
}

// RequiredEvents returns outstanding terms for the caller's entitled features.
// A missing client, an internal user, or an upstream error fails open.
func RequiredEvents(ctx context.Context, tsClient terms_service_client.TermsServiceClient, fsClient feature_service_client.FeatureServiceClient) []string {
	if !config.FeatureAccessible(ctx, config.Get().Features.LightwellTerms) {
		log.Ctx(ctx).Info().Msg("lightwell terms feature not enabled, returning required=false")
		return nil
	}
	id := identity.GetIdentity(ctx)
	if id.Identity.User != nil && id.Identity.User.Internal {
		log.Ctx(ctx).Debug().Msg("skipping terms check for internal Red Hat user")
		return nil
	}
	user := login(ctx)
	if user == "" {
		log.Ctx(ctx).Warn().Msg("no login found in request identity, returning required=false")
		return nil
	}
	if fsClient == nil {
		log.Ctx(ctx).Warn().Msg("feature service client is not configured, failing open for terms check")
		return nil
	}
	if tsClient == nil {
		log.Ctx(ctx).Warn().Msg("terms client is not configured, failing open for terms check")
		return nil
	}
	orgID := id.Identity.Internal.OrgID
	entitledFeatures, err := fsClient.GetEntitledFeatures(ctx, orgID)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("could not check entitled features for terms check, failing open (required=false)")
		return nil
	}
	if slices.Contains(entitledFeatures, config.LightwellClearinghouseFeature) {
		log.Ctx(ctx).Debug().Msg("skipping terms check for clearinghouse-entitled org")
		return nil
	}
	events, err := tsClient.GetRequiredEvents(ctx, user)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("terms service unavailable, failing open (required=false)")
		return nil
	}
	return filterEventsByEntitlement(ctx, events, entitledFeatures)
}

func filterEventsByEntitlement(ctx context.Context, events []string, entitledFeatures []string) []string {
	eventFeatureMap := config.Get().Clients.TermsService.EventFeatures()
	if len(eventFeatureMap) == 0 || len(events) == 0 {
		return events
	}
	featureSet := make(map[string]bool, len(entitledFeatures))
	for _, feature := range entitledFeatures {
		featureSet[feature] = true
	}
	var filtered []string
	for _, event := range events {
		requiredFeature, mapped := eventFeatureMap[event]
		if !mapped || featureSet[requiredFeature] {
			filtered = append(filtered, event)
		}
	}
	return filtered
}
