package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ya-lobur/go-url-shortener/migrations"
	"go.uber.org/zap"

	"github.com/ya-lobur/go-url-shortener/internal/config"
	"github.com/ya-lobur/go-url-shortener/internal/handler"
	"github.com/ya-lobur/go-url-shortener/internal/logger"
	"github.com/ya-lobur/go-url-shortener/internal/middleware"
	"github.com/ya-lobur/go-url-shortener/internal/repository"
	"github.com/ya-lobur/go-url-shortener/internal/service"
)

const (
	migrationTimeout = 30 * time.Second
	shutdownTimeout  = 5 * time.Second
)

func main() {
	cfg := config.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config.Config) error {
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	log, err := logger.New()
	if err != nil {
		return fmt.Errorf("initialize logger: %w", err)
	}
	defer log.Sync()
	var storage service.Storage
	var pinger handler.DatabasePinger
	switch {
	case cfg.Database.DSN != "":
		pool, err := pgxpool.New(ctx, cfg.Database.DSN)
		if err != nil {
			// A driver configuration error may contain credentials from the DSN.
			return fmt.Errorf("initialize PostgreSQL pool: check DATABASE_DSN or -d")
		}
		defer pool.Close()

		migrationCtx, cancel := context.WithTimeout(ctx, migrationTimeout)
		err = migrations.Up(migrationCtx, pool)
		cancel()
		if err != nil {
			return fmt.Errorf("apply PostgreSQL migrations: %w", err)
		}
		storage = repository.NewPostgresStorage(pool)
		pinger = pool
	case cfg.Storage.FilePath != "":
		fileStorage, err := repository.NewFileStorage(cfg.Storage.FilePath)
		if err != nil {
			return fmt.Errorf("initialize file storage: %w", err)
		}
		storage = fileStorage
	default:
		storage = repository.NewMemoryStorage()
	}

	router := handler.New(service.New(storage), pinger, cfg.Handler, log)
	server := &http.Server{
		Addr:    cfg.HTTP.RunAddr,
		Handler: middleware.RequestLogger(log)(router),
	}
	log.Info("Starting server", zap.String("address", cfg.HTTP.RunAddr))
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return fmt.Errorf("shut down HTTP server: %w", err)
		}
		return nil
	}
}
