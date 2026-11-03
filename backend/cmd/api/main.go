package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/remotex/remotex/backend/internal/cache"
	"github.com/remotex/remotex/backend/internal/config"
	"github.com/remotex/remotex/backend/internal/database"
	"github.com/remotex/remotex/backend/internal/server"
)

func main() {
	log := newLogger("info")
	cfg, err := config.Load()
	if err != nil {
		log.Error("config_load_failed", "err", err.Error())
		os.Exit(1)
	}
	log = newLogger(cfg.LogLevel)

	ctx := context.Background()

	pool, err := database.New(ctx, cfg.DBUrl)
	if err != nil {
		log.Error("db_connect_failed", "err", err.Error())
		os.Exit(1)
	}
	defer pool.Close()

	if err := database.Migrate(ctx, pool); err != nil {
		log.Error("db_migrate_failed", "err", err.Error())
		os.Exit(1)
	}
	log.Info("db_migrated")

	rdb, err := cache.New(ctx, cfg.RedisURL)
	if err != nil {
		log.Error("redis_connect_failed", "err", err.Error())
		os.Exit(1)
	}
	defer rdb.Close()

	handler := server.Build(cfg, pool, rdb, log)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Info("http_listening", "addr", cfg.HTTPAddr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http_listen_failed", "err", err.Error())
			os.Exit(1)
		}
	}()

	<-shutdown
	log.Info("shutdown_started")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown_error", "err", err.Error())
	}
	log.Info("shutdown_complete")
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}
