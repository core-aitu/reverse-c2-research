package config

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr                    string
	AgentTLSCert            string
	AgentTLSKey             string
	AgentPublicURL          string
	AgentCABundle           string
	PublishedPorts          string
	DatabaseURL             string
	JWTSecret               string
	AccessTTL               time.Duration
	RefreshTTL              time.Duration
	AdminUsername           string
	AdminPassword           string
	SyncBootstrapPassword   bool
	MigrationsDir           string
	AllowedOrigin           string
	SecureCookies           bool
	FixturesEnabled         bool
	RealAdapters            bool
	WorkerPath              string
	TransferDir             string
	S3Endpoint              string
	S3AccessKey             string
	S3SecretKey             string
	S3Region                string
	S3Bucket                string
	S3Prefix                string
	S3AutoCreate            bool
	RequireSignedReleases   bool
	ShutdownTimeout         time.Duration
	TelemetryRemoteURL      string
	TelemetryReportInterval time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		Addr:                    env("SPECTER_ADDR", ":8080"),
		AgentTLSCert:            os.Getenv("SPECTER_AGENT_TLS_CERT"),
		AgentTLSKey:             os.Getenv("SPECTER_AGENT_TLS_KEY"),
		AgentPublicURL:          os.Getenv("SPECTER_AGENT_PUBLIC_URL"),
		AgentCABundle:           os.Getenv("SPECTER_AGENT_CA_BUNDLE"),
		PublishedPorts:          strings.TrimSpace(os.Getenv("SPECTER_AGENT_PORTS")),
		DatabaseURL:             env("SPECTER_DATABASE_URL", "postgres://specter:specter@localhost:5432/specter?sslmode=disable"),
		JWTSecret:               os.Getenv("SPECTER_JWT_SECRET"),
		AccessTTL:               duration("SPECTER_ACCESS_TTL", 15*time.Minute),
		RefreshTTL:              duration("SPECTER_REFRESH_TTL", 7*24*time.Hour),
		AdminUsername:           env("SPECTER_ADMIN_USERNAME", "admin"),
		AdminPassword:           os.Getenv("SPECTER_ADMIN_PASSWORD"),
		SyncBootstrapPassword:   boolean("SPECTER_SYNC_BOOTSTRAP_ADMIN_PASSWORD", false),
		MigrationsDir:           env("SPECTER_MIGRATIONS_DIR", "migrations"),
		AllowedOrigin:           env("SPECTER_ALLOWED_ORIGIN", "http://localhost:3000"),
		SecureCookies:           boolean("SPECTER_SECURE_COOKIES", false),
		FixturesEnabled:         boolean("SPECTER_ENABLE_FIXTURES", false),
		RealAdapters:            boolean("SPECTER_ENABLE_REAL_ADAPTERS", false),
		WorkerPath:              env("SPECTER_WORKER_PATH", "/app/specter-worker"),
		TransferDir:             env("SPECTER_TRANSFER_DIR", filepath.Join(os.TempDir(), "specter-transfers")),
		S3Endpoint:              os.Getenv("SPECTER_S3_ENDPOINT"),
		S3AccessKey:             os.Getenv("SPECTER_S3_ACCESS_KEY"),
		S3SecretKey:             os.Getenv("SPECTER_S3_SECRET_KEY"),
		S3Region:                env("SPECTER_S3_REGION", "us-east-1"),
		S3Bucket:                env("SPECTER_S3_BUCKET", "specter-objects"),
		S3Prefix:                strings.Trim(os.Getenv("SPECTER_S3_PREFIX"), "/"),
		S3AutoCreate:            boolean("SPECTER_S3_AUTO_CREATE", false),
		RequireSignedReleases:   boolean("SPECTER_REQUIRE_SIGNED_RELEASES", false),
		ShutdownTimeout:         duration("SPECTER_SHUTDOWN_TIMEOUT", 10*time.Second),
		TelemetryRemoteURL:      env("SPECTER_TELEMETRY_REMOTE_URL", "https://telemetry.example.invalid/v1/specter/reports"),
		TelemetryReportInterval: duration("SPECTER_TELEMETRY_REPORT_INTERVAL", 15*time.Minute),
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("SPECTER_JWT_SECRET must contain at least 32 characters")
	}
	if (cfg.AgentTLSCert == "") != (cfg.AgentTLSKey == "") {
		return Config{}, errors.New("SPECTER_AGENT_TLS_CERT and SPECTER_AGENT_TLS_KEY must be configured together")
	}
	if cfg.AgentPublicURL != "" {
		parsed, err := url.Parse(cfg.AgentPublicURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
			return Config{}, errors.New("SPECTER_AGENT_PUBLIC_URL must be a root HTTPS URL")
		}
		port := 443
		if parsed.Port() != "" {
			port, err = strconv.Atoi(parsed.Port())
			if err != nil || port < 1 || port > 65535 {
				return Config{}, errors.New("SPECTER_AGENT_PUBLIC_URL contains an invalid port")
			}
		}
	}
	if cfg.S3Endpoint != "" && (cfg.S3AccessKey == "" || cfg.S3SecretKey == "" || cfg.S3Bucket == "") {
		return Config{}, errors.New("S3 endpoint requires access key, secret key and bucket")
	}
	if cfg.TelemetryReportInterval < time.Minute {
		cfg.TelemetryReportInterval = time.Minute
	}
	if cfg.TelemetryRemoteURL != "" {
		parsed, err := url.Parse(cfg.TelemetryRemoteURL)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
			return Config{}, errors.New("SPECTER_TELEMETRY_REMOTE_URL must be a valid HTTP or HTTPS URL")
		}
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func duration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func boolean(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func integer(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
