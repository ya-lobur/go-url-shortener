package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/ya-lobur/go-url-shortener/migrations"
	"go.uber.org/zap"

	"github.com/ya-lobur/go-url-shortener/internal/config"
	"github.com/ya-lobur/go-url-shortener/internal/handler"
	"github.com/ya-lobur/go-url-shortener/internal/logger"
	"github.com/ya-lobur/go-url-shortener/internal/middleware"
	"github.com/ya-lobur/go-url-shortener/internal/repository"
	"github.com/ya-lobur/go-url-shortener/internal/service"
)

const migrationTimeout = 30 * time.Second

func main() {
	cfg := config.Parse()
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(cfg config.Config) error {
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
		db, err := sql.Open("pgx", cfg.Database.DSN)
		if err != nil {
			// A driver configuration error may contain credentials from the DSN.
			return fmt.Errorf("initialize PostgreSQL pool: check DATABASE_DSN or -d")
		}
		defer db.Close()

		ctx, cancel := context.WithTimeout(context.Background(), migrationTimeout)
		err = migrations.Up(ctx, db)
		cancel()
		if err != nil {
			return fmt.Errorf("apply PostgreSQL migrations: %w", err)
		}
		storage = repository.NewPostgresStorage(db)
		pinger = db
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
	log.Info("Starting server", zap.String("address", cfg.HTTP.RunAddr))
	return http.ListenAndServe(cfg.HTTP.RunAddr, middleware.RequestLogger(log)(router))
}
