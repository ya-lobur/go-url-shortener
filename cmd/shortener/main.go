package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"go.uber.org/zap"

	"github.com/ya-lobur/go-url-shortener/internal/config"
	"github.com/ya-lobur/go-url-shortener/internal/handler"
	"github.com/ya-lobur/go-url-shortener/internal/logger"
	"github.com/ya-lobur/go-url-shortener/internal/middleware"
	"github.com/ya-lobur/go-url-shortener/internal/repository"
	"github.com/ya-lobur/go-url-shortener/internal/service"
)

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

	storage, err := repository.NewFileStorage(cfg.Storage.FilePath)
	if err != nil {
		return fmt.Errorf("initialize URL storage: %w", err)
	}

	var pinger handler.DatabasePinger
	if cfg.Database.DSN != "" {
		db, err := sql.Open("pgx", cfg.Database.DSN)
		if err != nil {
			// A driver configuration error may contain credentials from the DSN.
			return fmt.Errorf("initialize PostgreSQL pool: check DATABASE_DSN or -d")
		}
		defer db.Close()
		pinger = db
	}

	router := handler.New(service.New(storage), pinger, cfg.Handler, log)
	log.Info("Starting server", zap.String("address", cfg.HTTP.RunAddr))
	return http.ListenAndServe(cfg.HTTP.RunAddr, middleware.RequestLogger(log)(router))
}
