package config

import (
	"testing"
	"time"
)

func TestLoadFromEnvRetentionTTL(t *testing.T) {
	tests := []struct {
		value   string
		want    time.Duration
		wantErr bool
	}{
		{"", defaultRetentionTTL, false},
		{"48h", 48 * time.Hour, false},
		{"90m", 90 * time.Minute, false},
		{"30d", defaultRetentionTTL, true}, // Go durations have no "d" unit
		{"soon", defaultRetentionTTL, true},
		{"0", defaultRetentionTTL, true},
		{"0s", defaultRetentionTTL, true},
		{"-1h", defaultRetentionTTL, true},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Setenv("KMORTEM_RETENTION_TTL", tt.value)
			cfg, err := LoadFromEnv()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if cfg == nil || cfg.Retention.TTL != tt.want {
				t.Fatalf("TTL = %v, want %v", cfg.Retention.TTL, tt.want)
			}
		})
	}
}
