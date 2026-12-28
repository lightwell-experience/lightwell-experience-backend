package config

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	clowder "github.com/redhatinsights/app-common-go/pkg/api/v1"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
)

// DefaultAPIPath is the path segment under /api/<path>/v.../
// Change to "lightwell" when the service leaves the lightwell-next path.
const DefaultAPIPath = "lightwell-next"

const (
	// RedHatOrg is the caller org id rejected by EnforceOrgId.
	RedHatOrg = "-1"
	// CommunityOrg is the caller org id rejected by EnforceOrgId.
	CommunityOrg = "-2"
	// LightwellOrg is the catalog owner. Callers with this org are rejected.
	// Responses may still carry it.
	LightwellOrg = "-3"
	// LightwellDemoOrg is the demo catalog owner. Responses may carry it.
	LightwellDemoOrg = "-4"
	// LightwellDomainName is the Pulp domain for org -3.
	LightwellDomainName = "lightwell"
	// LightwellDemoDomainName is the Pulp domain for org -4.
	LightwellDemoDomainName = "public-lightwell-demo"
	// LightwellClearinghouseFeature is the Feature Service name that skips terms.
	LightwellClearinghouseFeature = "lightwell-clearinghouse"
	// RepositoryStatusValid is the status written when a repository import succeeds.
	RepositoryStatusValid = "Valid"
)

// DomainForOrg returns the Pulp domain stored on a catalog row.
func DomainForOrg(orgID string) (string, bool) {
	switch orgID {
	case LightwellOrg:
		return LightwellDomainName, true
	case LightwellDemoOrg:
		return LightwellDemoDomainName, true
	default:
		return "", false
	}
}

// RBACApplication is the rbac-client-go application string. It stays
// content-sources so existing repository permissions still apply.
const RBACApplication = "content-sources"

type Configuration struct {
	Loaded     bool       `mapstructure:"Loaded"`
	API        API        `mapstructure:"api"`
	Logging    Logging    `mapstructure:"logging"`
	Cloudwatch Cloudwatch `mapstructure:"cloudwatch"`
	Metrics    Metrics    `mapstructure:"metrics"`
	Database   Database   `mapstructure:"database"`
	Tasking    Tasking    `mapstructure:"tasking"`
	Clients    Clients    `mapstructure:"clients"`
	Features   FeatureSet `mapstructure:"features"`
	Mocks      Mocks      `mapstructure:"mocks"`
	Options    Options    `mapstructure:"options"`
}

// API holds HTTP API path settings.
type API struct {
	// Path is the /api/<path>/... segment (e.g. lightwell-next, later lightwell).
	Path string `mapstructure:"path"`
}

type Logging struct {
	Level   string `mapstructure:"level"`
	Console bool   `mapstructure:"console"`
	Color   bool   `mapstructure:"color"`
}

type Cloudwatch struct {
	Region  string `mapstructure:"region"`
	Key     string `mapstructure:"key"`
	Secret  string `mapstructure:"secret"`
	Session string `mapstructure:"session"`
	Group   string `mapstructure:"group"`
	Stream  string `mapstructure:"stream"`
}

// Metrics configures the Prometheus scrape endpoint.
type Metrics struct {
	Path string `mapstructure:"path"`
	Port int    `mapstructure:"port"`
}

// Database configures the Postgres connection.
type Database struct {
	Host       string `mapstructure:"host"`
	Port       int    `mapstructure:"port"`
	User       string `mapstructure:"user"`
	Password   string `mapstructure:"password"`
	Name       string `mapstructure:"name"`
	CACertPath string `mapstructure:"ca_cert_path"`
	PoolLimit  int    `mapstructure:"pool_limit"`
}

// Tasking configures the task worker pool.
type Tasking struct {
	PGXLogging          bool          `mapstructure:"pgx_logging"`
	Heartbeat           time.Duration `mapstructure:"heartbeat"`
	WorkerCount         int           `mapstructure:"worker_count"`
	RetryWaitUpperBound time.Duration `mapstructure:"retry_wait_upper_bound"`
	PoolLimit           int           `mapstructure:"pool_limit"`
}

// Clients holds external service configuration.
type Clients struct {
	Redis Redis `mapstructure:"redis"`
	// RbacBaseURL is the single Clowder rbac.service endpoint used by this process.
	RbacBaseURL       string `mapstructure:"rbac_base_url"`
	RbacTimeout       int    `mapstructure:"rbac_timeout"`
	RbacAuthenticated bool   `mapstructure:"rbac_authenticated"`
	RbacCACertPath    string `mapstructure:"rbac_ca_cert_path"`
	// Rbac accepts clients.rbac.clusters.<name>. Requests do not select a cluster.
	Rbac           RbacClusters   `mapstructure:"rbac"`
	Kessel         Kessel         `mapstructure:"kessel"`
	FeatureService FeatureService `mapstructure:"feature_service"`
	TermsService   TermsService   `mapstructure:"terms_service"`
	Lightwell      Lightwell      `mapstructure:"lightwell"`
	Pulp           Pulp           `mapstructure:"pulp"`
}

// Pulp is the Pulp API. A username selects basic auth and the client certificate is not sent.
// There is no Pulp database client.
type Pulp struct {
	Server         string `mapstructure:"server"`
	Username       string `mapstructure:"username"`
	Password       string `mapstructure:"password"`
	ClientCert     string `mapstructure:"client_cert"`
	ClientKey      string `mapstructure:"client_key"`
	CACert         string `mapstructure:"ca_cert"`
	ClientCertPath string `mapstructure:"client_cert_path"`
	ClientKeyPath  string `mapstructure:"client_key_path"`
	CACertPath     string `mapstructure:"ca_cert_path"`
}

// RbacClusters holds optional named RBAC endpoints.
type RbacClusters struct {
	Clusters map[string]RbacCluster `mapstructure:"clusters"`
}

// RbacCluster is one RBAC service endpoint.
type RbacCluster struct {
	URL           string `mapstructure:"url"`
	CACertPath    string `mapstructure:"ca_cert_path"`
	Authenticated bool   `mapstructure:"authenticated"`
}

// LookupRbacCluster resolves clients.rbac.clusters.<name>.
// The running process uses RbacBaseURL, the one Clowder endpoint.
func (c Clients) LookupRbacCluster(name string) (RbacCluster, bool) {
	if name == "" || c.Rbac.Clusters == nil {
		return RbacCluster{}, false
	}
	cluster, ok := c.Rbac.Clusters[name]
	if !ok || cluster.URL == "" {
		return RbacCluster{}, false
	}
	return cluster, true
}

// Kessel configures Inventory and the OIDC client used for Inventory and for
// an authenticated RBAC endpoint.
type Kessel struct {
	Server  string        `mapstructure:"server"`
	Auth    KesselAuth    `mapstructure:"auth"`
	Timeout time.Duration `mapstructure:"timeout"`
	// Clusters accepts clients.kessel.clusters.<name> inventory addresses.
	// This process uses Server.
	Clusters map[string]KesselCluster `mapstructure:"clusters"`
}

// KesselCluster is one Inventory address.
type KesselCluster struct {
	Server string `mapstructure:"server"`
}

// KesselInventoryServer returns the Inventory address.
// An empty name is clients.kessel.server. A name resolves clients.kessel.clusters.<name>.
func (c Clients) KesselInventoryServer(name string) (string, bool) {
	if name == "" {
		if c.Kessel.Server == "" {
			return "", false
		}
		return c.Kessel.Server, true
	}
	cluster, ok := c.Kessel.Clusters[name]
	if !ok || cluster.Server == "" {
		return "", false
	}
	return cluster.Server, true
}

// KesselAuth is the OIDC client-credentials config.
type KesselAuth struct {
	Enabled      bool   `mapstructure:"enabled"`
	ClientID     string `mapstructure:"client_id"`
	ClientSecret string `mapstructure:"client_secret"`
	OIDCIssuer   string `mapstructure:"oidc_issuer"`
	GrpcInsecure bool   `mapstructure:"grpc_insecure"`
}

// FeatureService is the entitlement service. Server is the origin; the client adds /v1 or /v2.
type FeatureService struct {
	Server         string `mapstructure:"server"`
	ClientCert     string `mapstructure:"client_cert"`
	ClientKey      string `mapstructure:"client_key"`
	CACert         string `mapstructure:"ca_cert"`
	ClientCertPath string `mapstructure:"client_cert_path"`
	ClientKeyPath  string `mapstructure:"client_key_path"`
	CACertPath     string `mapstructure:"ca_cert_path"`
}

// Configured reports whether the server and client certificate material are set.
func (fs FeatureService) Configured() bool {
	return fs.Server != "" && certPairSet(fs.ClientCert, fs.ClientCertPath, fs.ClientKey, fs.ClientKeyPath)
}

// Lightwell holds the CID mappings that set lightwellclearinghouse, lightwellclearinghouseread, and lightwellbeacon.
type Lightwell struct {
	// CIDOrgID is the mapping object from the cid-org-id-mapping secret.
	// Shape: {"CID-00000": ["20007461", "20012872"]}.
	CIDOrgID string `mapstructure:"cid_org_id"`
	// CIDUserMapping is the mapping object from the cid-user-mapping secret.
	// Shape: {"CID-00000": ["user-a", "user-b"]}.
	CIDUserMapping string `mapstructure:"cid_user_mapping"`
	// ClearinghouseMapping is parsed from CIDOrgID and CIDUserMapping during Load.
	ClearinghouseMapping ClearinghouseMapping `mapstructure:"-"`
}

// TermsService is the terms acceptance service.
type TermsService struct {
	Server          string `mapstructure:"server"`
	Site            string `mapstructure:"site"`
	EventFeatureMap string `mapstructure:"event_feature_map"`
	CacheVersion    string `mapstructure:"cache_version"`
	ClientCert      string `mapstructure:"client_cert"`
	ClientKey       string `mapstructure:"client_key"`
	CACert          string `mapstructure:"ca_cert"`
	ClientCertPath  string `mapstructure:"client_cert_path"`
	ClientKeyPath   string `mapstructure:"client_key_path"`
	CACertPath      string `mapstructure:"ca_cert_path"`
}

// Configured reports whether the server and client certificate material are set.
func (ts TermsService) Configured() bool {
	return ts.Server != "" && certPairSet(ts.ClientCert, ts.ClientCertPath, ts.ClientKey, ts.ClientKeyPath)
}

// EventFeatures parses EventFeatureMap into event -> feature-service name.
func (ts TermsService) EventFeatures() map[string]string {
	return parseEventFeatureMap(ts.EventFeatureMap)
}

// Events returns the configured terms event names.
func (ts TermsService) Events() []string {
	return slices.Collect(maps.Keys(ts.EventFeatures()))
}

func certPairSet(cert, certPath, key, keyPath string) bool {
	hasCert := cert != "" || certPath != ""
	hasKey := key != "" || keyPath != ""
	return hasCert && hasKey
}

// Redis configures the cache. An empty Host is a no-op cache.
type Redis struct {
	Host       string     `mapstructure:"host"`
	Port       int        `mapstructure:"port"`
	Username   string     `mapstructure:"username"`
	Password   string     `mapstructure:"password"`
	DB         int        `mapstructure:"db"`
	SslMode    bool       `mapstructure:"ssl_mode"`
	TLS        RedisTLS   `mapstructure:"tls"`
	Expiration Expiration `mapstructure:"expiration"`
}

// RedisTLS is the local TLS switch. Compose Redis stays plaintext, so Enabled defaults to false.
// Clowder transit encryption is stored separately on Redis.SslMode.
type RedisTLS struct {
	Enabled    bool   `mapstructure:"enabled"`
	CACertPath string `mapstructure:"ca_cert_path"`
}

// TLSEnabled reports whether the client should dial with TLS.
func (r Redis) TLSEnabled() bool {
	return r.SslMode || r.TLS.Enabled
}

// Expiration is how long cached values stay valid.
type Expiration struct {
	Rbac          time.Duration `mapstructure:"rbac"`
	FeatureStatus time.Duration `mapstructure:"feature_status"`
	Terms         time.Duration `mapstructure:"terms"`
}

// FeatureSet is the local flag set returned by GET /features/.
// JSON keys are the lowercased field names. LightwellLensInternalEntitledFeatures is not a flag.
type FeatureSet struct {
	Lightwell                             Feature   `mapstructure:"lightwell"`
	LightwellNotifications                Feature   `mapstructure:"lightwell_notifications"`
	LightwellLens                         Feature   `mapstructure:"lightwell_lens"`
	LightwellStoreUploads                 Feature   `mapstructure:"lightwell_store_uploads"`
	LightwellTerms                        Feature   `mapstructure:"lightwell_terms"`
	LightwellLensCoverageTracking         Feature   `mapstructure:"lightwell_lens_coverage_tracking"`
	Kessel                                Feature   `mapstructure:"kessel"`
	LightwellLensInternalEntitledFeatures *[]string `mapstructure:"lightwell_lens_internal_entitled_features"`
}

// Feature is one local flag and its allowlists.
type Feature struct {
	Enabled       bool      `mapstructure:"enabled"`
	Accounts      *[]string `mapstructure:"accounts"`
	Organizations *[]string `mapstructure:"organizations"`
	Users         *[]string `mapstructure:"users"`
}

// Options configures Feature Service entitlement lookups and Lightwell import.
type Options struct {
	FeatureFilter        []string `mapstructure:"feature_filter"`
	EntitleAll           bool     `mapstructure:"entitle_all"`
	LoadLightwellDemo    bool     `mapstructure:"load_lightwell_demo"`
	LightwellIgnoreRepos []string `mapstructure:"lightwell_ignore_repos"`
}

// Mocks configures the local RBAC and Inventory mocks.
type Mocks struct {
	Rbac   MockPrincipals `mapstructure:"rbac"`
	Kessel MockPrincipals `mapstructure:"kessel"`
}

// MockPrincipals lists usernames for the local authorization mocks.
type MockPrincipals struct {
	UserReadWrite     []string `mapstructure:"user_read_write"`
	UserRead          []string `mapstructure:"user_read"`
	UserNoPermissions []string `mapstructure:"user_no_permissions"`
}

var LoadedConfig Configuration

func Get() *Configuration {
	if !LoadedConfig.Loaded {
		Load()
	}
	return &LoadedConfig
}

// APIRoot is the /api/<path>/v1.0 prefix.
func (c *Configuration) APIRoot() string {
	return "/api/" + c.API.Path + "/v1.0"
}

// RedisURL is host:port for the Redis client.
func RedisURL() string {
	return fmt.Sprintf("%s:%d", Get().Clients.Redis.Host, Get().Clients.Redis.Port)
}

func readConfigFile(v *viper.Viper) {
	v.SetConfigName("config.yaml")
	v.SetConfigType("yaml")
	v.AddConfigPath("./configs/")
	v.AddConfigPath("../../configs/")

	if path, ok := os.LookupEnv("CONFIG_PATH"); ok {
		v.AddConfigPath(path)
	}
	err := v.ReadInConfig()
	if err != nil {
		log.Logger.Warn().Msgf("config.yaml file not loaded: %s", err.Error())
	}
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("Loaded", true)
	v.SetDefault("logging.level", "info")
	v.SetDefault("logging.console", true)
	v.SetDefault("logging.color", false)
	v.SetDefault("cloudwatch.region", "")
	v.SetDefault("cloudwatch.group", "")
	v.SetDefault("cloudwatch.stream", DefaultLogwatchStream())
	v.SetDefault("cloudwatch.session", "")
	v.SetDefault("cloudwatch.secret", "")
	v.SetDefault("cloudwatch.key", "")
	v.SetDefault("api.path", DefaultAPIPath)
	v.SetDefault("metrics.path", "/metrics")
	v.SetDefault("metrics.port", 9000)
	v.SetDefault("database.host", "")
	v.SetDefault("database.port", 5433)
	v.SetDefault("database.user", "lightwell")
	v.SetDefault("database.password", "lightwell")
	v.SetDefault("database.name", "lightwell")
	v.SetDefault("database.ca_cert_path", "")
	v.SetDefault("database.pool_limit", 10)
	v.SetDefault("tasking.heartbeat", time.Minute)
	v.SetDefault("tasking.worker_count", 3)
	v.SetDefault("tasking.pgx_logging", true)
	v.SetDefault("tasking.retry_wait_upper_bound", 12*time.Hour)
	v.SetDefault("tasking.pool_limit", 20)

	v.SetDefault("clients.redis.host", "")
	v.SetDefault("clients.redis.port", 6379)
	v.SetDefault("clients.redis.username", "")
	v.SetDefault("clients.redis.password", "")
	v.SetDefault("clients.redis.db", 0)
	v.SetDefault("clients.redis.ssl_mode", false)
	v.SetDefault("clients.redis.tls.enabled", false)
	v.SetDefault("clients.redis.tls.ca_cert_path", "")
	v.SetDefault("clients.redis.expiration.rbac", time.Minute)
	v.SetDefault("clients.redis.expiration.feature_status", time.Hour)
	v.SetDefault("clients.redis.expiration.terms", 24*time.Hour)

	v.SetDefault("clients.rbac_base_url", "")
	v.SetDefault("clients.rbac_timeout", 30)
	v.SetDefault("clients.rbac_authenticated", false)
	v.SetDefault("clients.rbac_ca_cert_path", "")

	v.SetDefault("clients.kessel.server", "")
	v.SetDefault("clients.kessel.timeout", 30*time.Second)
	v.SetDefault("clients.kessel.auth.enabled", false)
	v.SetDefault("clients.kessel.auth.client_id", "")
	v.SetDefault("clients.kessel.auth.client_secret", "")
	v.SetDefault("clients.kessel.auth.oidc_issuer", "")
	v.SetDefault("clients.kessel.auth.grpc_insecure", false)

	v.SetDefault("clients.feature_service.server", "")
	v.SetDefault("clients.feature_service.client_cert", "")
	v.SetDefault("clients.feature_service.client_key", "")
	v.SetDefault("clients.feature_service.ca_cert", "")
	v.SetDefault("clients.feature_service.client_cert_path", "")
	v.SetDefault("clients.feature_service.client_key_path", "")
	v.SetDefault("clients.feature_service.ca_cert_path", "")

	v.SetDefault("clients.terms_service.server", "")
	v.SetDefault("clients.terms_service.site", "")
	v.SetDefault("clients.terms_service.event_feature_map", "")
	v.SetDefault("clients.terms_service.cache_version", "1")
	v.SetDefault("clients.terms_service.client_cert", "")
	v.SetDefault("clients.terms_service.client_key", "")
	v.SetDefault("clients.terms_service.ca_cert", "")
	v.SetDefault("clients.terms_service.client_cert_path", "")
	v.SetDefault("clients.terms_service.client_key_path", "")
	v.SetDefault("clients.terms_service.ca_cert_path", "")

	v.SetDefault("clients.lightwell.cid_org_id", "")
	v.SetDefault("clients.lightwell.cid_user_mapping", "")

	v.SetDefault("clients.pulp.server", "")
	v.SetDefault("clients.pulp.username", "")
	v.SetDefault("clients.pulp.password", "")
	v.SetDefault("clients.pulp.client_cert", "")
	v.SetDefault("clients.pulp.client_key", "")
	v.SetDefault("clients.pulp.ca_cert", "")
	v.SetDefault("clients.pulp.client_cert_path", "")
	v.SetDefault("clients.pulp.client_key_path", "")
	v.SetDefault("clients.pulp.ca_cert_path", "")

	v.SetDefault("options.feature_filter", nil)
	v.SetDefault("options.entitle_all", false)
	v.SetDefault("options.load_lightwell_demo", true)
	v.SetDefault("options.lightwell_ignore_repos", []string{})

	setFeatureDefaults(v, "features.lightwell")
	setFeatureDefaults(v, "features.lightwell_notifications")
	setFeatureDefaults(v, "features.lightwell_lens")
	setFeatureDefaults(v, "features.lightwell_store_uploads")
	setFeatureDefaults(v, "features.lightwell_terms")
	setFeatureDefaults(v, "features.lightwell_lens_coverage_tracking")
	setFeatureDefaults(v, "features.kessel")
	v.SetDefault("features.lightwell_lens_internal_entitled_features", nil)
}

func setFeatureDefaults(v *viper.Viper, prefix string) {
	v.SetDefault(prefix+".enabled", false)
	v.SetDefault(prefix+".accounts", nil)
	v.SetDefault(prefix+".organizations", nil)
	v.SetDefault(prefix+".users", nil)
}

func Load() {
	v := viper.New()

	readConfigFile(v)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	setDefaults(v)
	applyClowderResources(v)
	applyClowderRbac(v)

	if err := v.Unmarshal(&LoadedConfig); err != nil {
		panic(fmt.Errorf("unable to decode config: %w", err))
	}
	LoadedConfig.Clients.Lightwell.ClearinghouseMapping = ParseClearinghouseMappings(
		LoadedConfig.Clients.Lightwell.CIDOrgID,
		LoadedConfig.Clients.Lightwell.CIDUserMapping,
	)
}

// applyClowderResources copies provisioned resource settings onto v.
func applyClowderResources(v *viper.Viper) {
	if !clowder.IsClowderEnabled() {
		return
	}
	cfg := clowder.LoadedConfig
	if cfg == nil {
		log.Error().Msg("Clowder is enabled but config is missing")
		return
	}
	applyClowderPostgres(v, cfg)
	applyClowderRedis(v, cfg)
	if cw := cfg.Logging.Cloudwatch; cw != nil {
		v.Set("cloudwatch.region", cw.Region)
		v.Set("cloudwatch.group", cw.LogGroup)
		v.Set("cloudwatch.secret", cw.SecretAccessKey)
		v.Set("cloudwatch.key", cw.AccessKeyId)
	}
}

func applyClowderPostgres(v *viper.Viper, cfg *clowder.AppConfig) {
	if cfg.Database == nil {
		log.Error().Msg("Clowder is enabled but database config is missing")
		return
	}

	v.Set("database.host", cfg.Database.Hostname)
	v.Set("database.port", cfg.Database.Port)
	v.Set("database.user", cfg.Database.Username)
	v.Set("database.password", cfg.Database.Password)
	v.Set("database.name", cfg.Database.Name)

	path, err := cfg.RdsCa()
	if err != nil {
		log.Error().Err(err).Msg("Cannot read RDS CA cert")
		return
	}
	v.Set("database.ca_cert_path", path)
}

func applyClowderRedis(v *viper.Viper, cfg *clowder.AppConfig) {
	if cfg.InMemoryDb == nil {
		log.Info().Msg("Clowder inMemoryDb is unset; redis client stays unconfigured")
		return
	}
	db := cfg.InMemoryDb
	v.Set("clients.redis.host", db.Hostname)
	v.Set("clients.redis.port", db.Port)
	if db.Username != nil {
		v.Set("clients.redis.username", *db.Username)
	}
	if db.Password != nil {
		v.Set("clients.redis.password", *db.Password)
	}
	ssl := false
	if db.SslMode != nil {
		ssl = *db.SslMode
	}
	v.Set("clients.redis.ssl_mode", ssl)
}

func applyClowderRbac(v *viper.Viper) {
	if !clowder.IsClowderEnabled() {
		return
	}
	baseURL, caPath, authenticated, err := ClowderRbacEndpoint()
	if err != nil {
		log.Error().Err(err).Msg("RBAC client disabled: clowder rbac.service endpoint is missing")
		v.Set("clients.rbac_base_url", "")
		v.Set("clients.rbac_ca_cert_path", "")
		v.Set("clients.rbac_authenticated", false)
		return
	}
	v.Set("clients.rbac_base_url", baseURL)
	v.Set("clients.rbac_ca_cert_path", caPath)
	v.Set("clients.rbac_authenticated", authenticated)
}

// ClowderRbacEndpoint resolves the rbac base url, CA path, and auth mode from the Clowder v2 dependency endpoint.
func ClowderRbacEndpoint() (baseURL string, caPath string, authenticated bool, err error) {
	ep, ok := clowder.GetV2DependencyEndpoint("rbac", "service")
	if !ok || ep.Uri == "" {
		return "", "", false, fmt.Errorf("clowder v2 dependency endpoint rbac.service not found")
	}
	if ep.CaCertificate != nil {
		caPath = *ep.CaCertificate
	}
	return strings.TrimRight(ep.Uri, "/") + "/api/rbac/v1", caPath, ep.Authenticated, nil
}

// FeatureAccessible reports whether the caller may use a local flag.
// A disabled flag is never accessible. With no allowlists, an enabled flag is accessible to every caller.
func FeatureAccessible(ctx context.Context, feature Feature) bool {
	if !feature.Enabled {
		return false
	}
	if feature.Accounts == nil && feature.Users == nil && feature.Organizations == nil {
		return true
	}
	id := identity.GetIdentity(ctx)
	if feature.Accounts != nil && slices.Contains(*feature.Accounts, id.Identity.AccountNumber) {
		return true
	}
	if feature.Organizations != nil && slices.Contains(*feature.Organizations, id.Identity.OrgID) {
		return true
	}
	if feature.Users != nil && ((id.Identity.User != nil && slices.Contains(*feature.Users, id.Identity.User.Username)) ||
		(id.Identity.ServiceAccount != nil && slices.Contains(*feature.Users, id.Identity.ServiceAccount.Username))) {
		return true
	}
	return false
}

func parseEventFeatureMap(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]string{}
	}
	if strings.HasPrefix(raw, "{") {
		parsed := map[string]string{}
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
			return parsed
		}
		log.Warn().Str("raw", raw).Msg("event_feature_map looks like JSON but failed to parse, falling back to key:value format")
	}
	eventFeatures := map[string]string{}
	for pair := range strings.SplitSeq(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		event, feature, ok := strings.Cut(pair, ":")
		event = strings.TrimSpace(event)
		feature = strings.TrimSpace(feature)
		if !ok || event == "" || feature == "" {
			continue
		}
		eventFeatures[event] = feature
	}
	return eventFeatures
}

// DatabaseConnection reports whether this process should open Postgres.
// An empty host skips the connection when Clowder is disabled.
// When Clowder is enabled, an empty host is a configuration error.
func DatabaseConnection() (bool, error) {
	if Get().Database.Host != "" {
		return true, nil
	}
	if clowder.IsClowderEnabled() {
		return false, fmt.Errorf("database host is empty and Clowder is enabled")
	}
	return false, nil
}
