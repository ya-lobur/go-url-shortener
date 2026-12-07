package config_test

import (
	"flag"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ya-lobur/go-url-shortener/internal/config"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  map[string]string
		want config.Config
	}{
		{
			name: "defaults",
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8080"},
				Handler: config.HandlerConfig{BaseURL: "http://localhost:8080"},
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "address_flag",
			args: []string{"-a", "localhost:8081"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8081"},
				Handler: config.HandlerConfig{BaseURL: "http://localhost:8080"},
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "base_url_flag",
			args: []string{"-b", "https://flags.example"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8080"},
				Handler: config.HandlerConfig{BaseURL: "https://flags.example"},
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "both_flags",
			args: []string{"-a", "localhost:8081", "-b", "https://flags.example"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8081"},
				Handler: config.HandlerConfig{BaseURL: "https://flags.example"},
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "address_environment",
			env:  map[string]string{"SERVER_ADDRESS": "localhost:8082"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8082"},
				Handler: config.HandlerConfig{BaseURL: "http://localhost:8080"},
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "base_url_environment",
			env:  map[string]string{"BASE_URL": "https://env.example"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8080"},
				Handler: config.HandlerConfig{BaseURL: "https://env.example"},
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "both_environment_variables",
			env:  map[string]string{"SERVER_ADDRESS": "localhost:8082", "BASE_URL": "https://env.example"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8082"},
				Handler: config.HandlerConfig{BaseURL: "https://env.example"},
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "environment_overrides_flags",
			args: []string{"-a", "localhost:8081", "-b", "https://flags.example"},
			env:  map[string]string{"SERVER_ADDRESS": "localhost:8082", "BASE_URL": "https://env.example"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8082"},
				Handler: config.HandlerConfig{BaseURL: "https://env.example"},
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "environment_address_and_flag_base_url",
			args: []string{"-b", "https://flags.example"},
			env:  map[string]string{"SERVER_ADDRESS": "localhost:8082"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8082"},
				Handler: config.HandlerConfig{BaseURL: "https://flags.example"},
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "flag_address_and_environment_base_url",
			args: []string{"-a", "localhost:8081"},
			env:  map[string]string{"BASE_URL": "https://env.example"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8081"},
				Handler: config.HandlerConfig{BaseURL: "https://env.example"},
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "empty_environment_overrides_flags",
			args: []string{"-a", "localhost:8081", "-b", "https://flags.example"},
			env:  map[string]string{"SERVER_ADDRESS": "", "BASE_URL": ""},
			want: config.Config{
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "empty_environment_overrides_defaults",
			env:  map[string]string{"SERVER_ADDRESS": "", "BASE_URL": ""},
			want: config.Config{
				Storage: config.StorageConfig{FilePath: "shortener-storage.json"},
			},
		},
		{
			name: "file_storage_flag",
			args: []string{"-f", "flags.json"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8080"},
				Handler: config.HandlerConfig{BaseURL: "http://localhost:8080"},
				Storage: config.StorageConfig{FilePath: "flags.json"},
			},
		},
		{
			name: "file_storage_environment_overrides_flag",
			args: []string{"-f", "flags.json", "-a", "localhost:8081"},
			env:  map[string]string{"FILE_STORAGE_PATH": "env.json"},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8081"},
				Handler: config.HandlerConfig{BaseURL: "http://localhost:8080"},
				Storage: config.StorageConfig{FilePath: "env.json"},
			},
		},
		{
			name: "empty_file_storage_environment_overrides_flag",
			args: []string{"-f", "flags.json"},
			env:  map[string]string{"FILE_STORAGE_PATH": ""},
			want: config.Config{
				HTTP:    config.HTTPConfig{RunAddr: "localhost:8080"},
				Handler: config.HandlerConfig{BaseURL: "http://localhost:8080"},
			},
		},
	}

	// These subtests change process-wide state and must run sequentially.
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, name := range []string{"SERVER_ADDRESS", "BASE_URL", "FILE_STORAGE_PATH"} {
				// Register restoration before removing the variable entirely.
				t.Setenv(name, "")
				require.NoError(t, os.Unsetenv(name))
			}
			for name, value := range tt.env {
				t.Setenv(name, value)
			}

			originalArgs, originalFlags := os.Args, flag.CommandLine
			t.Cleanup(func() {
				os.Args, flag.CommandLine = originalArgs, originalFlags
			})
			os.Args = append([]string{"shortener"}, tt.args...)
			flag.CommandLine = flag.NewFlagSet("shortener", flag.ExitOnError)

			assert.Equal(t, tt.want, config.Parse())
		})
	}
}

func TestValidate(t *testing.T) {
	for _, tt := range []struct {
		name, runAddr, baseURL, wantError string
	}{
		{"valid", ":8080", "https://short.example/links/", ""},
		{"empty_address", "", "https://short.example", "SERVER_ADDRESS"},
		{"blank_address", " \t", "https://short.example", "SERVER_ADDRESS"},
		{"empty_base_url", ":8080", "", "BASE_URL"},
		{"blank_base_url", ":8080", " \t", "BASE_URL"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.Config{
				HTTP:    config.HTTPConfig{RunAddr: tt.runAddr},
				Handler: config.HandlerConfig{BaseURL: tt.baseURL},
			}
			if tt.wantError == "" {
				require.NoError(t, cfg.Validate())
				return
			}
			require.ErrorContains(t, cfg.Validate(), tt.wantError)
		})
	}
}
