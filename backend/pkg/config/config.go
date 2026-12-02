// Package config loads service configuration from environment variables.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Common holds configuration shared by every BinStore service.
type Common struct {
	Service       string
	Env           string
	Port          string
	DatabaseURL   string
	RedisURL      string
	NatsURL       string
	JWTSecret     string
	InternalToken string
	PublicBaseURL string
}

// IsDev reports whether the service runs in development mode.
func (c Common) IsDev() bool { return c.Env == "development" || c.Env == "dev" || c.Env == "" }

// Load reads the common configuration for the named service.
func Load(service string) Common {
	return Common{
		Service:       service,
		Env:           Get("APP_ENV", "development"),
		Port:          Get("PORT", "8080"),
		DatabaseURL:   Get("DATABASE_URL", ""),
		RedisURL:      Get("REDIS_URL", "redis://localhost:6379/0"),
		NatsURL:       Get("NATS_URL", "nats://localhost:4222"),
		JWTSecret:     Get("JWT_SECRET", "dev-secret-change-me"),
		InternalToken: Get("INTERNAL_TOKEN", "dev-internal-token"),
		PublicBaseURL: strings.TrimRight(Get("PUBLIC_BASE_URL", "http://localhost:8080"), "/"),
	}
}

// Get returns the environment variable or a default.
func Get(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// Int returns an integer environment variable or a default.
func Int(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

// Float returns a float environment variable or a default.
func Float(key string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(key), 64); err == nil {
		return v
	}
	return def
}

// Bool returns a boolean environment variable or a default.
func Bool(key string, def bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

// Duration returns a duration environment variable or a default.
func Duration(key string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return v
	}
	return def
}
