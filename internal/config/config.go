package config

import (
	"errors"
	"flag"
	"os"
	"strings"
)

// Config contains the application settings.
type Config struct {
	HTTP     HTTPConfig
	Handler  HandlerConfig
	Storage  StorageConfig
	Database DatabaseConfig
}

type HTTPConfig struct{ RunAddr string }
type HandlerConfig struct {
	BaseURL    string
	AuthSecret string
}
type StorageConfig struct{ FilePath string }
type DatabaseConfig struct{ DSN string }

// Parse reads command-line flags and applies environment overrides.
func Parse() Config {
	var cfg Config
	flag.StringVar(&cfg.HTTP.RunAddr, "a", "localhost:8080", "address and port to run server")
	flag.StringVar(&cfg.Handler.BaseURL, "b", "http://localhost:8080", "base URL for shortened links")
	flag.StringVar(&cfg.Storage.FilePath, "f", "", "path to the JSON file with shortened links")
	flag.StringVar(&cfg.Database.DSN, "d", "", "PostgreSQL connection string")
	flag.Parse()

	if runAddr, ok := os.LookupEnv("SERVER_ADDRESS"); ok {
		cfg.HTTP.RunAddr = runAddr
	}
	if baseURL, ok := os.LookupEnv("BASE_URL"); ok {
		cfg.Handler.BaseURL = baseURL
	}
	cfg.Handler.AuthSecret = os.Getenv("AUTH_SECRET")
	if path, ok := os.LookupEnv("FILE_STORAGE_PATH"); ok {
		cfg.Storage.FilePath = path
	}
	if dsn, ok := os.LookupEnv("DATABASE_DSN"); ok {
		cfg.Database.DSN = dsn
	}

	return cfg
}

// Validate checks the required settings after all overrides are applied.
func (cfg Config) Validate() error {
	if strings.TrimSpace(cfg.HTTP.RunAddr) == "" {
		return errors.New("SERVER_ADDRESS (-a) requires a non-empty value")
	}
	if strings.TrimSpace(cfg.Handler.BaseURL) == "" {
		return errors.New("BASE_URL (-b) requires a non-empty value")
	}
	if cfg.Handler.AuthSecret != "" && len(cfg.Handler.AuthSecret) < 32 {
		return errors.New("AUTH_SECRET must be at least 32 bytes")
	}
	return nil
}
