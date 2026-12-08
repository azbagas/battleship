package main

import (
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"

	"github.com/azbagas/battleship/backend/internal/admin"
	"github.com/azbagas/battleship/backend/internal/ws"
)

// serverConfig holds runtime configuration parsed from .env files and environment variables via Viper.
type serverConfig struct {
	Port              string
	LogLevel          string
	LogFormat         string
	DBPath            string
	AllowedOrigins    []string
	MaxPayloadBytes   int64
	MaxConnsPerIP     int
	RateLimit         float64
	RateBurst         float64
	IdleTimeoutSec    int
	TrustProxy        bool
	AdminPassword     string
	AdminCookieSecret string
	AdminCookieSecure bool
}

// loadConfig reads server configuration from .env (if present) and OS environment variables.
func loadConfig() serverConfig {
	return loadConfigFromPaths(".", "backend")
}

// loadConfigFromPaths builds a Viper instance searching the given directories for a .env file,
// with OS environment variables taking precedence over file values.
func loadConfigFromPaths(configPaths ...string) serverConfig {
	v := viper.New()
	v.SetDefault("PORT", "8080")
	v.SetDefault("LOG_LEVEL", "INFO")
	v.SetDefault("LOG_FORMAT", "text")
	v.SetDefault("RATE_LIMIT_MESSAGES_PER_SEC", 10.0)
	v.SetDefault("RATE_LIMIT_BURST", 20.0)
	v.SetDefault("TRUST_PROXY", false)
	v.SetDefault("ADMIN_COOKIE_SECURE", false)

	if len(configPaths) > 0 {
		v.SetConfigName(".env")
		v.SetConfigType("env")
		for _, p := range configPaths {
			v.AddConfigPath(p)
		}
		if err := v.ReadInConfig(); err != nil {
			var notFound viper.ConfigFileNotFoundError
			if !errors.As(err, &notFound) {
				slog.Warn("failed to read .env config file", "error", err)
			}
		}
	}

	v.AutomaticEnv()

	port := strings.TrimSpace(v.GetString("PORT"))
	if port == "" {
		port = "8080"
	}

	dbPath := strings.TrimSpace(v.GetString("DB_PATH"))
	if dbPath == "" {
		dbPath = strings.TrimSpace(v.GetString("SQLITE_PATH"))
	}
	if dbPath == "" {
		dbPath = "battleship.db"
	}

	cfg := serverConfig{
		Port:              port,
		LogLevel:          strings.TrimSpace(v.GetString("LOG_LEVEL")),
		LogFormat:         strings.TrimSpace(v.GetString("LOG_FORMAT")),
		DBPath:            dbPath,
		RateLimit:         10.0,
		RateBurst:         20.0,
		TrustProxy:        parseBoolString(v.GetString("TRUST_PROXY")),
		AdminPassword:     v.GetString("ADMIN_PASSWORD"),
		AdminCookieSecret: v.GetString("ADMIN_COOKIE_SECRET"),
		AdminCookieSecure: parseBoolString(v.GetString("ADMIN_COOKIE_SECURE")),
	}

	if allowedOriginsStr := v.GetString("ALLOWED_ORIGINS"); allowedOriginsStr != "" {
		for _, p := range strings.Split(allowedOriginsStr, ",") {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				cfg.AllowedOrigins = append(cfg.AllowedOrigins, trimmed)
			}
		}
	}

	if maxPayloadStr := strings.TrimSpace(v.GetString("MAX_PAYLOAD_BYTES")); maxPayloadStr != "" {
		if bytes, err := strconv.ParseInt(maxPayloadStr, 10, 64); err == nil && bytes > 0 {
			cfg.MaxPayloadBytes = bytes
		}
	}

	if maxConnsIPStr := strings.TrimSpace(v.GetString("MAX_CONNS_PER_IP")); maxConnsIPStr != "" {
		if maxConns, err := strconv.Atoi(maxConnsIPStr); err == nil && maxConns > 0 {
			cfg.MaxConnsPerIP = maxConns
		}
	}

	if rateStr := strings.TrimSpace(v.GetString("RATE_LIMIT_MESSAGES_PER_SEC")); rateStr != "" {
		if r, err := strconv.ParseFloat(rateStr, 64); err == nil && r > 0 {
			cfg.RateLimit = r
		}
	}

	if burstStr := strings.TrimSpace(v.GetString("RATE_LIMIT_BURST")); burstStr != "" {
		if b, err := strconv.ParseFloat(burstStr, 64); err == nil && b > 0 {
			cfg.RateBurst = b
		}
	}

	if idleStr := strings.TrimSpace(v.GetString("IDLE_TIMEOUT_SEC")); idleStr != "" {
		if sec, err := strconv.Atoi(idleStr); err == nil && sec > 0 {
			cfg.IdleTimeoutSec = sec
		}
	}

	return cfg
}

func parseBoolString(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	return strings.EqualFold(trimmed, "true") || trimmed == "1"
}

// buildAdminConfig converts serverConfig into admin.Config.
func buildAdminConfig(cfg serverConfig) admin.Config {
	return admin.Config{
		Password:     cfg.AdminPassword,
		CookieSecret: cfg.AdminCookieSecret,
		CookieSecure: cfg.AdminCookieSecure,
		TrustProxy:   cfg.TrustProxy,
	}
}

// buildWSOptions converts serverConfig into ws.HandlerOption values.
func buildWSOptions(cfg serverConfig) []ws.HandlerOption {
	var opts []ws.HandlerOption
	if len(cfg.AllowedOrigins) > 0 {
		opts = append(opts, ws.WithAllowedOrigins(cfg.AllowedOrigins))
	}
	if cfg.MaxPayloadBytes > 0 {
		opts = append(opts, ws.WithMaxPayloadBytes(cfg.MaxPayloadBytes))
	}
	if cfg.MaxConnsPerIP > 0 {
		opts = append(opts, ws.WithIPLimit(cfg.MaxConnsPerIP))
	}
	opts = append(opts, ws.WithRateLimit(cfg.RateLimit, cfg.RateBurst))
	if cfg.IdleTimeoutSec > 0 {
		opts = append(opts, ws.WithIdleTimeout(time.Duration(cfg.IdleTimeoutSec)*time.Second))
	}
	if cfg.TrustProxy {
		opts = append(opts, ws.WithTrustProxy(true))
	}
	return opts
}
