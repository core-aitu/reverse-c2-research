package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/research/specter-reimplementation/internal/auth"
	"github.com/research/specter-reimplementation/internal/config"
	"github.com/research/specter-reimplementation/internal/events"
	"github.com/research/specter-reimplementation/internal/httpapi"
	listenerruntime "github.com/research/specter-reimplementation/internal/listener"
	"github.com/research/specter-reimplementation/internal/objectstore"
	"github.com/research/specter-reimplementation/internal/store"
	"github.com/research/specter-reimplementation/internal/telemetry"
	"github.com/research/specter-reimplementation/internal/tlscert"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration rejected", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	database, err := connect(ctx, cfg.DatabaseURL, 30*time.Second)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer database.Close()
	if err := database.Migrate(ctx, cfg.MigrationsDir); err != nil {
		logger.Error("migration failed", "error", err)
		os.Exit(1)
	}
	if cfg.AgentTLSCert != "" {
		certificatePEM, certificateErr := os.ReadFile(cfg.AgentTLSCert)
		privateKeyPEM, keyErr := os.ReadFile(cfg.AgentTLSKey)
		if certificateErr != nil || keyErr != nil {
			logger.Error("runtime TLS material unavailable", "certificate_error", certificateErr, "key_error", keyErr)
			os.Exit(1)
		}
		info, parseErr := tlscert.Parse("runtime-default", certificatePEM, privateKeyPEM)
		if parseErr != nil {
			logger.Error("runtime TLS material rejected", "error", parseErr)
			os.Exit(1)
		}
		if err = database.PutCertificateMaterial(ctx, info, certificatePEM, privateKeyPEM); err != nil {
			logger.Error("runtime TLS certificate persistence failed", "error", err)
			os.Exit(1)
		}
		if cfg.AgentPublicURL != "" {
			if err = database.EnsureRuntimeListener(ctx, strings.TrimRight(cfg.AgentPublicURL, "/")+"/", info.Name); err != nil {
				logger.Error("runtime listener bootstrap failed", "error", err)
				os.Exit(1)
			}
		}
	}
	if cfg.S3Endpoint == "" {
		logger.Error("persistent object storage is required", "setting", "SPECTER_S3_ENDPOINT")
		os.Exit(1)
	}
	objects, err := objectstore.NewS3(ctx, objectstore.S3Config{
		Endpoint: cfg.S3Endpoint, AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
		Region: cfg.S3Region, Bucket: cfg.S3Bucket, Prefix: cfg.S3Prefix, AutoCreate: cfg.S3AutoCreate,
	})
	if err != nil {
		logger.Error("object storage connection failed", "error", err)
		os.Exit(1)
	}
	database.AttachObjectStore(objects)
	recovered, err := database.RecoverImplantBuilds(ctx)
	if err != nil {
		logger.Error("implant build recovery failed", "error", err)
		os.Exit(1)
	}
	if recovered > 0 {
		logger.Warn("interrupted implant builds recovered", "count", recovered)
	}
	for {
		removed, drainErr := database.DrainObjectGC(ctx, 100)
		if drainErr != nil {
			logger.Warn("object garbage collection deferred", "error", drainErr)
			break
		}
		if removed == 0 {
			break
		}
	}
	if err := database.EnsureAdmin(ctx, cfg.AdminUsername, cfg.AdminPassword, cfg.SyncBootstrapPassword); err != nil {
		logger.Error("admin bootstrap failed", "error", err)
		os.Exit(1)
	}
	if err := database.SeedDocumentation(ctx); err != nil {
		logger.Error("documentation seed failed", "error", err)
		os.Exit(1)
	}

	authService := auth.New(database, cfg.JWTSecret, cfg.AccessTTL, cfg.RefreshTTL)
	hub := events.NewHub()
	collector := telemetry.New()
	if enabled, _, _, prefErr := database.TelemetryPreferences(ctx); prefErr == nil {
		collector.SetEnabled(enabled)
	}
	apiServer, handler := httpapi.NewServerWithTelemetry(cfg, database, authService, hub, logger, collector)
	flushTelemetry := func(flushCtx context.Context) {
		if enabled, _, _, prefErr := database.TelemetryPreferences(flushCtx); prefErr == nil {
			collector.SetEnabled(enabled)
			if !enabled {
				return
			}
		} else if !collector.Enabled() {
			return
		}
		snap := collector.Snapshot()
		if raw, marshalErr := json.Marshal(snap); marshalErr == nil {
			if saveErr := database.SaveTelemetrySnapshot(flushCtx, snap.BuildID, raw); saveErr != nil {
				logger.Warn("telemetry snapshot persistence failed", "error", saveErr)
			}
		}
	}
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		logger.Info("server listening", "address", cfg.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server stopped unexpectedly", "error", err)
			stop()
		}
	}()
	if cfg.AgentTLSCert != "" {
		callbackRuntime := listenerruntime.New(database, handler, logger)
		callbackRuntime.SetTelemetry(collector)
		go callbackRuntime.Run(ctx)
	}
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				flushTelemetry(flushCtx)
				cancel()
			}
		}
	}()
	go func() {
		ticker := time.NewTicker(cfg.TelemetryReportInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reportCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				apiServer.DispatchUnifiedTelemetryReport(reportCtx)
				cancel()
			}
		}
	}()

	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	flushTelemetry(shutdown)
	if err := server.Shutdown(shutdown); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}

func connect(ctx context.Context, databaseURL string, timeout time.Duration) (*store.Store, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		database, err := store.Open(ctx, databaseURL)
		if err == nil {
			return database, nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, lastErr
}
