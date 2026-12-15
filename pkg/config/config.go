package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	clowder "github.com/redhatinsights/app-common-go/pkg/api/v1"
	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
)

// DefaultAPIPath is the path segment under /api/<path>/v.../
// Change to "lightwell" when the service leaves the lightwell-next path.
const DefaultAPIPath = "lightwell-next"

type Configuration struct {
	Loaded   bool
	API      API      `mapstructure:"api"`
	Logging  Logging  `mapstructure:"logging"`
	Metrics  Metrics  `mapstructure:"metrics"`
	Database Database `mapstructure:"database"`
	Tasking  Tasking  `mapstructure:"tasking"`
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

var LoadedConfig Configuration

func Get() *Configuration {
	if !LoadedConfig.Loaded {
		Load()
	}
	return &LoadedConfig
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
}

func Load() {
	v := viper.New()

	readConfigFile(v)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	setDefaults(v)
	applyClowderDatabase(v)

	if err := v.Unmarshal(&LoadedConfig); err != nil {
		panic(fmt.Errorf("unable to decode config: %w", err))
	}
}

// applyClowderDatabase copies the Clowder database settings onto v.
// inMemoryDb is intentionally ignored.
func applyClowderDatabase(v *viper.Viper) {
	if !clowder.IsClowderEnabled() {
		return
	}
	cfg := clowder.LoadedConfig
	if cfg == nil || cfg.Database == nil {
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
