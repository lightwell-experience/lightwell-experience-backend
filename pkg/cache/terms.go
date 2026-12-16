package cache

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// TermsScope identifies one terms observation.
// Endpoint is the normalized isrequired endpoint used by the terms client.
type TermsScope struct {
	Endpoint string
	Site     string
	Login    string
	Event    string
	Version  string
}

// TermsOperationTimeout bounds one terms cache read or write.
const TermsOperationTimeout = 50 * time.Millisecond

const termsNotRequiredMarker = "not_required"

// TermsKey hashes endpoint, site, login, event, and version.
func TermsKey(scope TermsScope) string {
	encoded, _ := json.Marshal([]string{scope.Endpoint, scope.Site, scope.Login, scope.Event, scope.Version})
	sum := sha256.Sum256(encoded)
	return fmt.Sprintf("terms-not-required:v1:%x", sum)
}

func termsRedisOptions() (*redis.Options, error) {
	opts, err := redisOptions()
	if err != nil {
		return nil, err
	}
	opts.DialTimeout = TermsOperationTimeout
	opts.PoolTimeout = TermsOperationTimeout
	opts.ReadTimeout = TermsOperationTimeout
	opts.WriteTimeout = TermsOperationTimeout
	opts.ContextTimeoutEnabled = true
	opts.MaxRetries = -1
	opts.DialerRetries = 1
	return opts, nil
}

func (c *redisCache) GetTermsNotRequired(ctx context.Context, scope TermsScope) (bool, error) {
	operationCtx, cancel := context.WithTimeout(ctx, TermsOperationTimeout)
	defer cancel()
	value, err := c.get(operationCtx, TermsKey(scope))
	if err != nil {
		return false, err
	}
	if string(value) != termsNotRequiredMarker {
		return false, fmt.Errorf("invalid terms cache marker")
	}
	return true, nil
}

func (c *redisCache) SetTermsNotRequired(ctx context.Context, scope TermsScope, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	operationCtx, cancel := context.WithTimeout(ctx, TermsOperationTimeout)
	defer cancel()
	return c.client.Set(operationCtx, TermsKey(scope), termsNotRequiredMarker, ttl).Err()
}
