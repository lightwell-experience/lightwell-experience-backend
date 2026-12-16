package terms_service_client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/cache"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/rs/zerolog/log"
)

const maxTermsResponseBytes = 1 << 10

var loginPattern = regexp.MustCompile(`^[A-Za-z0-9._@+-]+$`)

// TermsServiceClient checks whether a login still owes a terms event.
type TermsServiceClient interface {
	IsTermsAcceptanceRequired(ctx context.Context, login string) (bool, error)
	GetRequiredEvents(ctx context.Context, login string) ([]string, error)
}

type termsServiceImpl struct {
	client       http.Client
	endpointURL  string
	site         string
	events       []string
	cache        cache.Cache
	cacheTTL     time.Duration
	cacheVersion string
}

// NewTermsServiceClient returns nil when the server or client cert is empty, or when the cert cannot be loaded.
func NewTermsServiceClient() TermsServiceClient {
	if !config.Get().Clients.TermsService.Configured() {
		log.Info().Msg("Terms client disabled: server or cert is empty")
		return nil
	}
	httpClient, err := config.GetHTTPClient(&config.TermsServiceCertUser{}, true)
	if err != nil {
		log.Error().Err(err).Msg("Terms client disabled")
		return nil
	}
	ts := config.Get().Clients.TermsService
	endpointURL, err := buildEndpointURL(ts.Server)
	if err != nil {
		log.Error().Err(err).Msg("Terms client disabled")
		return nil
	}
	return &termsServiceImpl{
		client:       httpClient,
		endpointURL:  endpointURL,
		site:         ts.Site,
		events:       ts.Events(),
		cache:        cache.InitializeTerms(),
		cacheTTL:     config.Get().Clients.Redis.Expiration.Terms,
		cacheVersion: ts.CacheVersion,
	}
}

func buildEndpointURL(baseURL string) (string, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("parsing terms service base URL: %w", err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", fmt.Errorf("unsupported terms service URL scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("terms service base URL missing host")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.RawQuery, u.Fragment = "", ""
	u.User = nil
	return u.JoinPath("svcrest", "terms", "presentation", "isrequired").String(), nil
}

func (t *termsServiceImpl) IsTermsAcceptanceRequired(ctx context.Context, login string) (bool, error) {
	required, err := t.GetRequiredEvents(ctx, login)
	if err != nil {
		return false, err
	}
	return len(required) > 0, nil
}

func (t *termsServiceImpl) isEventRequired(ctx context.Context, login string, event string) (bool, error) {
	if !loginPattern.MatchString(login) {
		return false, fmt.Errorf("invalid login for terms service request")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	scope := cache.TermsScope{
		Endpoint: t.endpointURL,
		Site:     t.site,
		Login:    login,
		Event:    event,
		Version:  t.cacheVersion,
	}
	cacheEnabled := t.cacheTTL > 0 && t.cache != nil
	if cacheEnabled {
		hit, err := t.cache.GetTermsNotRequired(ctx, scope)
		if hit && err == nil {
			log.Ctx(ctx).Debug().Str("event", event).Str("cache_status", "hit").Msg("terms cache lookup")
			return false, nil
		}
		if err != nil && !errors.Is(err, cache.ErrNotFound) {
			log.Ctx(ctx).Warn().Err(err).Str("event", event).Msg("terms cache read failed")
		}
	}
	required, err := t.fetchEventRequired(ctx, login, event)
	if err != nil {
		return false, err
	}
	if !required && cacheEnabled {
		if err := t.cache.SetTermsNotRequired(ctx, scope, t.cacheTTL); err != nil {
			log.Ctx(ctx).Warn().Err(err).Str("event", event).Msg("terms cache write failed")
		}
	}
	return required, nil
}

func (t *termsServiceImpl) fetchEventRequired(ctx context.Context, login, event string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.endpointURL, nil)
	if err != nil {
		return false, fmt.Errorf("building isrequired request for event %q: %w", event, err)
	}
	params := url.Values{}
	params.Set("login", login)
	params.Set("site", t.site)
	params.Set("event", event)
	req.URL.RawQuery = params.Encode()

	resp, err := t.client.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		log.Ctx(ctx).Error().Err(err).Str("event", event).Msg("terms service isrequired call failed")
		return false, fmt.Errorf("terms service isrequired for event %q: %w", event, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTermsResponseBytes+1))
	if err != nil {
		return false, fmt.Errorf("reading isrequired response for event %q: %w", event, err)
	}
	if resp.StatusCode != http.StatusOK {
		log.Ctx(ctx).Error().Int("status", resp.StatusCode).Str("event", event).Msg("terms service isrequired returned non-OK status")
		return false, fmt.Errorf("terms service isrequired for event %q returned %d", event, resp.StatusCode)
	}
	if len(body) > maxTermsResponseBytes {
		return false, fmt.Errorf("isrequired response for event %q exceeds size limit", event)
	}
	trimmed := strings.TrimSpace(string(body))
	switch {
	case strings.EqualFold(trimmed, "true"):
		return true, nil
	case strings.EqualFold(trimmed, "false"):
		if err := ctx.Err(); err != nil {
			return false, err
		}
		return false, nil
	default:
		return false, fmt.Errorf("invalid isrequired boolean for event %q", event)
	}
}

// GetRequiredEvents returns the configured events that still require acceptance.
func (t *termsServiceImpl) GetRequiredEvents(ctx context.Context, login string) ([]string, error) {
	var required []string
	for _, event := range t.events {
		ok, err := t.isEventRequired(ctx, login, event)
		if err != nil {
			return nil, err
		}
		if ok {
			required = append(required, event)
		}
	}
	return required, nil
}
