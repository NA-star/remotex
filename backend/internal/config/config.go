package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Env           string
	HTTPAddr      string
	DBUrl         string
	RedisURL      string
	JWTSecret     string
	JWTIssuer     string
	JWTAudience   string
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
	VerifyTTL     time.Duration
	ResetTTL      time.Duration
	PublicBaseURL string
	LogLevel      string
	CORSOrigin    string
	RateLimitAuth int
	RateLimitWin  time.Duration
}

func Load() (Config, error) {
	c := Config{
		Env:           getenv("RX_ENV", "development"),
		HTTPAddr:      getenv("RX_HTTP_ADDR", ":8080"),
		DBUrl:         getenv("RX_DB_URL", ""),
		RedisURL:      getenv("RX_REDIS_URL", "redis://localhost:6379/0"),
		JWTSecret:     getenv("RX_JWT_SECRET", ""),
		JWTIssuer:     getenv("RX_JWT_ISSUER", "remotex"),
		JWTAudience:   getenv("RX_JWT_AUDIENCE", "remotex-clients"),
		PublicBaseURL: getenv("RX_PUBLIC_BASE_URL", "http://localhost:8080"),
		LogLevel:      getenv("RX_LOG_LEVEL", "info"),
		CORSOrigin:    getenv("RX_CORS_ORIGIN", "*"),
	}
	var err error
	if c.AccessTTL, err = getdur("RX_ACCESS_TTL", 15*time.Minute); err != nil {
		return c, err
	}
	if c.RefreshTTL, err = getdur("RX_REFRESH_TTL", 720*time.Hour); err != nil {
		return c, err
	}
	if c.VerifyTTL, err = getdur("RX_VERIFY_TTL", 48*time.Hour); err != nil {
		return c, err
	}
	if c.ResetTTL, err = getdur("RX_RESET_TTL", 1*time.Hour); err != nil {
		return c, err
	}
	if c.RateLimitWin, err = getdur("RX_RATE_WINDOW", time.Minute); err != nil {
		return c, err
	}
	c.RateLimitAuth, _ = strconv.Atoi(getenv("RX_RATE_LIMIT_AUTH", "10"))

	// ---- Validation ----
	if c.DBUrl == "" {
		return c, fmt.Errorf("RX_DB_URL is required")
	}
	if c.JWTSecret == "" {
		if c.Env == "production" {
			return c, fmt.Errorf("RX_JWT_SECRET is required in production")
		}
		// Deterministic dev-only secret. NOT acceptable in production.
		c.JWTSecret = "dev-insecure-secret-change-me-32-bytes-min!!"
	}
	if len(c.JWTSecret) < 32 {
		return c, fmt.Errorf("RX_JWT_SECRET must be at least 32 bytes")
	}
	if c.Env == "production" && c.JWTSecret == "dev-insecure-secret-change-me-32-bytes-min!!" {
		return c, fmt.Errorf("RX_JWT_SECRET is using the development default; refusing to start in production")
	}
	return c, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getdur(k string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(k)
	if v == "" {
		return def, nil
	}
	return time.ParseDuration(v)
}
