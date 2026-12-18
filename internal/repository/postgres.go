package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const postgresQueryTimeout = 3 * time.Second

// PostgresStorage persists URL mappings in PostgreSQL.
type PostgresStorage struct {
	db *sql.DB
}

func NewPostgresStorage(db *sql.DB) *PostgresStorage {
	return &PostgresStorage{db: db}
}

func (s *PostgresStorage) Save(ctx context.Context, id, originalURL string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, postgresQueryTimeout)
	defer cancel()

	result, err := s.db.ExecContext(ctx, `
		INSERT INTO short_urls (short_id, original_url)
		VALUES ($1, $2)
		ON CONFLICT (short_id) DO NOTHING
	`, id, originalURL)
	if err != nil {
		return false, err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return inserted == 1, nil
}

func (s *PostgresStorage) Get(ctx context.Context, id string) (string, bool, error) {
	// PostgreSQL text cannot represent invalid UTF-8 or contain a NUL byte.
	if !utf8.ValidString(id) || strings.IndexByte(id, 0) >= 0 {
		return "", false, nil
	}

	ctx, cancel := context.WithTimeout(ctx, postgresQueryTimeout)
	defer cancel()

	var originalURL string
	err := s.db.QueryRowContext(ctx, `
		SELECT original_url
		FROM short_urls
		WHERE short_id = $1
	`, id).Scan(&originalURL)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read URL from PostgreSQL: %w", err)
	}

	return originalURL, true, nil
}
