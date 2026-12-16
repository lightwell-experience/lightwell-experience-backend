// Package cache stores RBAC access lists, Feature Service entitlement status,
// and negative Terms answers.
package cache

import (
	"context"
	"errors"
	"time"

	"github.com/RedHatInsights/rbac-client-go"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/rs/zerolog/log"
)

// ErrNotFound is returned when a key is absent.
var ErrNotFound = errors.New("not found in cache")

// Cache is the application cache. An empty Redis host uses NoOp.
type Cache interface {
	GetTermsNotRequired(ctx context.Context, scope TermsScope) (bool, error)
	SetTermsNotRequired(ctx context.Context, scope TermsScope, ttl time.Duration) error

	GetAccessList(ctx context.Context) (rbac.AccessList, error)
	SetAccessList(ctx context.Context, accessList rbac.AccessList) error

	GetFeatureStatus(ctx context.Context, orgID string) (*api.FeatureStatus, error)
	SetFeatureStatus(ctx context.Context, orgID string, response api.FeatureStatus) error
}

// Initialize returns a Redis cache, or a no-op cache when the host is empty or TLS setup fails.
func Initialize() Cache {
	if config.Get().Clients.Redis.Host == "" {
		log.Warn().Msg("Redis host is empty; application cache is disabled")
		return NewNoOpCache()
	}
	opts, err := redisOptions()
	if err != nil {
		log.Error().Err(err).Msg("Redis client disabled")
		return NewNoOpCache()
	}
	return &redisCache{client: newRedisClient(opts)}
}

// InitializeTerms returns the Redis client used for negative terms answers.
// Timeouts are short so a slow cache cannot stall a request.
func InitializeTerms() Cache {
	if config.Get().Clients.Redis.Host == "" {
		return NewNoOpCache()
	}
	opts, err := termsRedisOptions()
	if err != nil {
		log.Error().Err(err).Msg("Redis terms client disabled")
		return NewNoOpCache()
	}
	return &redisCache{client: newRedisClient(opts)}
}
