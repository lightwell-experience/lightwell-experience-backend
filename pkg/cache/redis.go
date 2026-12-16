package cache

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/RedHatInsights/rbac-client-go"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/redis/go-redis/v9"
)

type redisCache struct {
	client *redis.Client
}

func newRedisClient(opts *redis.Options) *redis.Client {
	return redis.NewClient(opts)
}

func redisOptions() (*redis.Options, error) {
	c := config.Get().Clients.Redis
	opts := &redis.Options{
		Addr:     config.RedisURL(),
		Username: c.Username,
		Password: c.Password,
		DB:       c.DB,
	}
	tlsConfig, err := redisTLSConfig(c)
	if err != nil {
		return nil, err
	}
	opts.TLSConfig = tlsConfig
	return opts, nil
}

func redisTLSConfig(r config.Redis) (*tls.Config, error) {
	if !r.TLSEnabled() {
		return nil, nil
	}
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: r.Host,
	}
	if r.TLS.CACertPath == "" {
		pool, err := x509.SystemCertPool()
		if err != nil {
			return nil, fmt.Errorf("system cert pool: %w", err)
		}
		cfg.RootCAs = pool
		return cfg, nil
	}
	pemBytes, err := os.ReadFile(r.TLS.CACertPath)
	if err != nil {
		return nil, fmt.Errorf("read redis ca certificate: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		return nil, fmt.Errorf("parse redis ca certificate %s", r.TLS.CACertPath)
	}
	cfg.RootCAs = pool
	return cfg, nil
}

// authKey includes the org and the RBAC base URL so one cluster cannot reuse another's access list.
func authKey(ctx context.Context) string {
	id := identity.GetIdentity(ctx)
	orgID := id.Identity.OrgID
	if orgID == "" {
		orgID = id.Identity.Internal.OrgID
	}
	username := ""
	switch {
	case id.Identity.User != nil:
		username = id.Identity.User.Username
	case id.Identity.ServiceAccount != nil:
		username = id.Identity.ServiceAccount.Username
	}
	return fmt.Sprintf("rbac-access:%s:%s:%s", config.Get().Clients.RbacBaseURL, orgID, username)
}

func featureStatusKey(orgID string) string {
	return fmt.Sprintf("feature-status:%s", orgID)
}

func (c *redisCache) GetAccessList(ctx context.Context) (rbac.AccessList, error) {
	if _, ok := accessSubject(ctx); !ok {
		return nil, ErrNotFound
	}
	buf, err := c.get(ctx, authKey(ctx))
	if err != nil {
		return nil, fmt.Errorf("redis get error: %w", err)
	}
	var accessList rbac.AccessList
	if err := json.Unmarshal(buf, &accessList); err != nil {
		return nil, fmt.Errorf("redis unmarshal error: %w", err)
	}
	return accessList, nil
}

func (c *redisCache) SetAccessList(ctx context.Context, accessList rbac.AccessList) error {
	if _, ok := accessSubject(ctx); !ok {
		return ErrNotFound
	}
	buf, err := json.Marshal(accessList)
	if err != nil {
		return fmt.Errorf("unable to marshal for Redis cache: %w", err)
	}
	return c.client.Set(ctx, authKey(ctx), buf, config.Get().Clients.Redis.Expiration.Rbac).Err()
}

func accessSubject(ctx context.Context) (string, bool) {
	id := identity.GetIdentity(ctx)
	orgID := id.Identity.OrgID
	if orgID == "" {
		orgID = id.Identity.Internal.OrgID
	}
	if orgID == "" {
		return "", false
	}
	switch {
	case id.Identity.User != nil && id.Identity.User.Username != "":
		return id.Identity.User.Username, true
	case id.Identity.ServiceAccount != nil && id.Identity.ServiceAccount.Username != "":
		return id.Identity.ServiceAccount.Username, true
	default:
		return "", false
	}
}

func (c *redisCache) GetFeatureStatus(ctx context.Context, orgID string) (*api.FeatureStatus, error) {
	buf, err := c.get(ctx, featureStatusKey(orgID))
	if err != nil {
		return nil, fmt.Errorf("redis get error: %w", err)
	}
	var status api.FeatureStatus
	if err := json.Unmarshal(buf, &status); err != nil {
		return nil, fmt.Errorf("redis unmarshal error: %w", err)
	}
	return &status, nil
}

func (c *redisCache) SetFeatureStatus(ctx context.Context, orgID string, response api.FeatureStatus) error {
	buf, err := json.Marshal(response)
	if err != nil {
		return fmt.Errorf("unable to marshal for Redis cache: %w", err)
	}
	return c.client.Set(ctx, featureStatusKey(orgID), buf, config.Get().Clients.Redis.Expiration.FeatureStatus).Err()
}

func (c *redisCache) get(ctx context.Context, key string) ([]byte, error) {
	cmd := c.client.Get(ctx, key)
	if errors.Is(cmd.Err(), redis.Nil) {
		return nil, ErrNotFound
	}
	if cmd.Err() != nil {
		return nil, fmt.Errorf("redis error: %w", cmd.Err())
	}
	buf, err := cmd.Bytes()
	if err != nil {
		return nil, fmt.Errorf("redis bytes conversion error: %w", err)
	}
	return buf, nil
}
