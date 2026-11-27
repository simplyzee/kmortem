package config

import (
	"fmt"
	"os"
	"time"
)

const (
	defaultRetentionTTL = 30 * 24 * time.Hour
)

// RetentionConfig holds TTL configuration for NodeReports.
type RetentionConfig struct {
	// TTL is how long NodeReport objects live in the cluster.
	// Measured from NodeReport creation timestamp.
	TTL time.Duration
}

// Config is the top-level operator configuration.
type Config struct {
	Retention RetentionConfig
}

// Default returns a Config populated with default values.
func Default() *Config {
	return &Config{
		Retention: RetentionConfig{
			TTL: defaultRetentionTTL,
		},
	}
}

// LoadFromEnv loads configuration from environment variables, falling back to defaults.
//
// Supported environment variables:
//
//	KMORTEM_RETENTION_TTL - positive duration string, e.g. "720h" (default: 720h / 30 days)
//
// A value that is not a valid positive duration is ignored in favour of the
// default, and returned as an error so the caller can warn about it: a zero
// or negative TTL would otherwise delete every report as soon as it completed.
func LoadFromEnv() (*Config, error) {
	cfg := Default()

	if v := os.Getenv("KMORTEM_RETENTION_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		switch {
		case err != nil:
			return cfg, fmt.Errorf("KMORTEM_RETENTION_TTL=%q is not a valid duration (use e.g. 720h); using the default %s", v, defaultRetentionTTL)
		case d <= 0:
			return cfg, fmt.Errorf("KMORTEM_RETENTION_TTL=%q must be positive; using the default %s", v, defaultRetentionTTL)
		}
		cfg.Retention.TTL = d
	}

	return cfg, nil
}
