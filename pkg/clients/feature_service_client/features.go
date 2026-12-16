package feature_service_client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/cache"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	ce "github.com/lightwell-experience/lightwell-experience-backend/pkg/errors"
	"github.com/rs/zerolog/log"
)

// FeaturesResponse is the Feature Service feature catalog.
type FeaturesResponse struct {
	Features []Feature `json:"features"`
}

// Feature is one catalog entry from GET /v1.
type Feature struct {
	Name  string  `json:"name"`
	Rules []Rules `json:"rules"`
}

// Rules is one feature rule.
type Rules struct {
	MatchProducts []MatchProducts `json:"matchProducts"`
}

// MatchProducts lists engineering ids on a rule.
type MatchProducts struct {
	EngIDs []int `json:"engIds"`
}

type featureStatusResponse struct {
	Features []struct {
		Name string `json:"name"`
	} `json:"features"`
}

// ListFeatures calls GET {server}/v1. Server is the origin.
func (fs featureServiceImpl) ListFeatures(ctx context.Context) (FeaturesResponse, int, error) {
	statusCode := http.StatusInternalServerError
	endpoint := strings.TrimRight(config.Get().Clients.FeatureService.Server, "/") + "/v1"
	body, statusCode, err := fs.get(ctx, endpoint, statusCode)
	if err != nil {
		return FeaturesResponse{}, statusCode, err
	}
	var featResp FeaturesResponse
	if err := json.Unmarshal(body, &featResp); err != nil {
		return FeaturesResponse{}, statusCode, fmt.Errorf("error during unmarshal response body: %w", err)
	}
	return featResp, statusCode, nil
}

// GetFeatureStatusByOrgID calls GET {server}/v2/featureStatus.
func (fs featureServiceImpl) GetFeatureStatusByOrgID(ctx context.Context, orgID string) (api.FeatureStatus, int, error) {
	statusCode := http.StatusInternalServerError
	features := config.Get().Options.FeatureFilter
	params := url.Values{}
	params.Set("accountId", orgID)
	for _, feature := range features {
		params.Add("features", feature)
	}
	endpoint := strings.TrimRight(config.Get().Clients.FeatureService.Server, "/") + "/v2/featureStatus?" + params.Encode()
	body, statusCode, err := fs.get(ctx, endpoint, statusCode)
	if err != nil {
		return api.FeatureStatus{}, statusCode, err
	}
	var featStatus featureStatusResponse
	if err := json.Unmarshal(body, &featStatus); err != nil {
		return api.FeatureStatus{}, statusCode, fmt.Errorf("error during unmarshal response body: %w", err)
	}
	entitled := make([]string, 0, len(featStatus.Features))
	for _, feature := range featStatus.Features {
		entitled = append(entitled, feature.Name)
	}
	return api.FeatureStatus{OrgID: orgID, FeatureList: entitled}, statusCode, nil
}

// GetEntitledFeatures returns the org's entitled features, using the Redis cache on a hit.
func (fs featureServiceImpl) GetEntitledFeatures(ctx context.Context, orgID string) ([]string, error) {
	entitledFeatures := []string{"RHEL-OS-x86_64", "lightwell-network-demo"}
	if config.Get().Clients.FeatureService.Server == "" || orgID == config.RedHatOrg {
		if config.Get().Options.EntitleAll {
			return config.Get().Options.FeatureFilter, nil
		}
		return entitledFeatures, nil
	}

	cacheHit, err := fs.cache.GetFeatureStatus(ctx, orgID)
	if err != nil && !errors.Is(err, cache.ErrNotFound) {
		log.Error().Err(err).Msg("featureStatus: error reading from cache")
	}
	if cacheHit != nil {
		return append(entitledFeatures, cacheHit.FeatureList...), nil
	}

	features, statusCode, err := fs.GetFeatureStatusByOrgID(ctx, orgID)
	if err != nil {
		return entitledFeatures, ce.NewErrorResponse(statusCode, "error checking feature status", err.Error())
	}
	entitledFeatures = append(entitledFeatures, features.FeatureList...)
	if err := fs.cache.SetFeatureStatus(ctx, orgID, features); err != nil {
		log.Error().Err(err).Msg("featureStatus: error writing to cache")
	}
	return entitledFeatures, nil
}

func (fs featureServiceImpl) get(ctx context.Context, endpoint string, statusCode int) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, statusCode, fmt.Errorf("error creating new http request: %w", err)
	}
	resp, err := fs.client.Do(req)
	if err != nil {
		return nil, statusCode, fmt.Errorf("error during GET request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, statusCode, fmt.Errorf("error during read response body: %w", err)
	}
	if resp.StatusCode != 0 {
		statusCode = resp.StatusCode
	}
	if statusCode < 200 || statusCode >= 300 {
		return nil, statusCode, fmt.Errorf("unexpected status code with body: %s", string(body))
	}
	return body, statusCode, nil
}
