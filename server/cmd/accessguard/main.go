package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/accessguard/accessguard/server/internal/app"
	"github.com/accessguard/accessguard/server/internal/config"
	"github.com/accessguard/accessguard/server/internal/crypto"
	"github.com/accessguard/accessguard/server/internal/db"
)

func main() {
	cfg := config.Load()
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLevel(cfg.LogLevel)}))

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	migPath := cfg.MigrationsPath
	if !filepath.IsAbs(migPath) {
		if _, err := os.Stat(migPath); err != nil {
			migPath = filepath.Join("server", "migrations")
		}
	}
	if err := db.Migrate(ctx, pool, migPath); err != nil {
		log.Error("migrate", "err", err)
		os.Exit(1)
	}

	key, err := crypto.ParseMasterKey(cfg.SecretsMasterKeyHex)
	if err != nil {
		log.Error("master key", "err", err)
		os.Exit(1)
	}
	_ = os.MkdirAll(filepath.Join(cfg.DataDir, "updates"), 0o750)

	application := app.New(cfg, pool, log, key)
	if err := application.Bootstrap(ctx); err != nil {
		log.Error("bootstrap", "err", err)
		os.Exit(1)
	}
	application.StartWorkers(ctx)

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           application.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       140 * time.Second,
		WriteTimeout:      140 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Info("listening", "addr", cfg.ListenAddr, "version", cfg.AppVersion)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("listen", "err", err)
			cancel()
		}
	}()

	<-ctx.Done()
	shutdownCtx, c := context.WithTimeout(context.Background(), 15*time.Second)
	defer c()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("shutdown complete")
}

func parseLevel(s string) slog.Level {
	switch s {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
