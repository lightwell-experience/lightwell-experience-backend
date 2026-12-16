package feature_service_client

import (
	"context"
	"net/http"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/cache"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/rs/zerolog/log"
)

// FeatureServiceClient reads entitlement data from the Feature Service.
type FeatureServiceClient interface {
	ListFeatures(ctx context.Context) (features FeaturesResponse, statusCode int, err error)
	GetFeatureStatusByOrgID(ctx context.Context, orgID string) (featureStatus api.FeatureStatus, statusCode int, err error)
	GetEntitledFeatures(ctx context.Context, orgID string) (features []string, err error)
}

type featureServiceImpl struct {
	client http.Client
	cache  cache.Cache
}

// NewFeatureServiceClient returns nil when the server or client cert is empty, or when the cert cannot be loaded.
func NewFeatureServiceClient() FeatureServiceClient {
	if !config.Get().Clients.FeatureService.Configured() {
		log.Info().Msg("Feature Service client disabled: server or cert is empty")
		return nil
	}
	httpClient, err := config.GetHTTPClient(&config.FeatureServiceCertUser{}, true)
	if err != nil {
		log.Error().Err(err).Msg("Feature Service client disabled")
		return nil
	}
	return featureServiceImpl{
		client: httpClient,
		cache:  cache.Initialize(),
	}
}
