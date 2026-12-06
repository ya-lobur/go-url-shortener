package config

import (
	"flag"
	"os"
)

// Config contains the application settings.
type Config struct {
	HTTP    HTTPConfig
	Handler HandlerConfig
	Storage StorageConfig
}

type HTTPConfig struct{ RunAddr string }
type HandlerConfig struct{ BaseURL string }
type StorageConfig struct{ FilePath string }

// Parse reads command-line flags and applies environment overrides.
func Parse() Config {
	var cfg Config
	flag.StringVar(&cfg.HTTP.RunAddr, "a", "localhost:8080", "address and port to run server")
	flag.StringVar(&cfg.Handler.BaseURL, "b", "http://localhost:8080", "base URL for shortened links")
	flag.StringVar(&cfg.Storage.FilePath, "f", "shortener-storage.json", "path to the JSON file with shortened links")
	flag.Parse()

	if runAddr := os.Getenv("SERVER_ADDRESS"); runAddr != "" {
		cfg.HTTP.RunAddr = runAddr
	}
	if baseURL := os.Getenv("BASE_URL"); baseURL != "" {
		cfg.Handler.BaseURL = baseURL
	}
	if path, ok := os.LookupEnv("FILE_STORAGE_PATH"); ok {
		cfg.Storage.FilePath = path
	}

	return cfg
}
