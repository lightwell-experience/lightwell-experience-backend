package rbac

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/RedHatInsights/rbac-client-go"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/cache"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/kessel_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/rs/zerolog"
)

// ClientWrapper answers whether the caller may perform verb on resource.
type ClientWrapper interface {
	Allowed(ctx context.Context, resource Resource, verb Verb) (bool, error)
}

// ClientWrapperImpl caches RBAC v1 access lists and checks them locally.
type ClientWrapperImpl struct {
	client  rbac.Client
	timeout time.Duration
	cache   cache.Cache
}

// NewClientWrapperImpl builds an RBAC client for baseURL.
// The application string is content-sources.
func NewClientWrapperImpl(baseURL string, timeout time.Duration) (ClientWrapper, error) {
	if baseURL == "" {
		return nil, fmt.Errorf("rbac base url is empty")
	}
	if timeout < 0 {
		return nil, fmt.Errorf("rbac timeout is negative")
	}
	httpClient, err := kessel_client.RbacHTTPClient(timeout)
	if err != nil {
		return nil, fmt.Errorf("could not create rbac http client: %w", err)
	}
	client := rbac.NewClient(baseURL, config.RBACApplication)
	client.HTTPClient = httpClient
	return &ClientWrapperImpl{
		client:  client,
		timeout: timeout,
		cache:   cache.Initialize(),
	}, nil
}

// Allowed reports whether the caller has application:resource:verb.
func (r *ClientWrapperImpl) Allowed(ctx context.Context, resource Resource, verb Verb) (bool, error) {
	logger := zerolog.Ctx(ctx)
	var acl rbac.AccessList
	cacheHit := false
	if r.cache != nil {
		var err error
		acl, err = r.cache.GetAccessList(ctx)
		cacheHit = err == nil
		if err != nil && !errors.Is(err, cache.ErrNotFound) {
			logger.Error().Err(err).Msg("cache error")
		}
	}
	if !cacheHit {
		reqCtx, cancel := context.WithTimeout(ctx, r.timeout)
		defer cancel()
		var err error
		acl, err = r.client.GetAccess(reqCtx, identity.GetRawIdentity(reqCtx), "")
		if err != nil {
			if r.cache != nil {
				_ = r.cache.SetAccessList(ctx, rbac.AccessList{})
			}
			return false, err
		}
		if r.cache != nil {
			if err := r.cache.SetAccessList(ctx, acl); err != nil {
				logger.Error().Err(err).Msg("Failed to cache Access List")
			}
		}
	}
	return acl.IsAllowed(config.RBACApplication, string(resource), string(verb)), nil
}
