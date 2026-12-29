package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ya-lobur/go-url-shortener/internal/model"
	"github.com/ya-lobur/go-url-shortener/migrations"
)

const (
	postgresStartupTimeout = 30 * time.Second
	postgresQueryTimeout   = 3 * time.Second
	shortIDConstraint      = "short_urls_short_id_key"
	originalURLIndex       = "short_urls_original_url_uidx"
)

func uniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation && pgErr.ConstraintName == constraint
}

// PostgresStorage persists URL mappings in PostgreSQL.
// It must be initialized with NewPostgresStorage before accessing the database.
type PostgresStorage struct {
	pool *pgxpool.Pool
}

// NewPostgresStorage opens a pool and applies migrations before returning the storage.
func NewPostgresStorage(ctx context.Context, dsn string) (*PostgresStorage, error) {
	ctx, cancel := context.WithTimeout(ctx, postgresStartupTimeout)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		// A driver configuration error may contain credentials from the DSN.
		return nil, errors.New("initialize PostgreSQL pool: check DATABASE_DSN or -d")
	}
	if err := migrations.Up(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("apply PostgreSQL migrations: %w", err)
	}
	return &PostgresStorage{pool: pool}, nil
}

// Close releases the PostgreSQL pool owned by the storage.
func (s *PostgresStorage) Close() {
	s.pool.Close()
}

// Ping checks connectivity through the storage's pool.
func (s *PostgresStorage) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *PostgresStorage) Save(ctx context.Context, id, originalURL string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, postgresQueryTimeout)
	defer cancel()

	_, err := s.pool.Exec(ctx, `
		INSERT INTO short_urls (short_id, original_url)
		VALUES ($1, $2)
	`, id, originalURL)
	switch {
	case err == nil:
		return true, nil
	case uniqueViolation(err, shortIDConstraint):
		return false, nil
	case uniqueViolation(err, originalURLIndex):
		var existingID string
		err := s.pool.QueryRow(ctx, `
			SELECT short_id FROM short_urls WHERE original_url = $1
		`, originalURL).Scan(&existingID)
		if err != nil {
			return false, fmt.Errorf("read short ID for existing URL: %w", err)
		}
		return false, &model.URLAlreadyExistsError{ID: existingID}
	default:
		return false, fmt.Errorf("insert URL: %w", err)
	}
}

func (s *PostgresStorage) SaveBatch(ctx context.Context, mappings []model.URLMapping) ([]string, bool, error) {
	if len(mappings) == 0 {
		return []string{}, true, nil
	}

	candidateIDs := make([]string, len(mappings))
	originalURLs := make([]string, len(mappings))
	for i, mapping := range mappings {
		candidateIDs[i] = mapping.ID
		originalURLs[i] = mapping.OriginalURL
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, false, fmt.Errorf("begin URL batch transaction: %w", err)
	}
	defer func() {
		// Rollback must release the pooled connection even if the request was canceled.
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), postgresQueryTimeout)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	// Choose the first candidate ID per original URL and process URL keys in a consistent order.
	_, err = tx.Exec(ctx, `
		INSERT INTO short_urls (short_id, original_url)
		SELECT DISTINCT ON (original_url) short_id, original_url
		FROM unnest($1::text[], $2::text[]) WITH ORDINALITY AS batch(short_id, original_url, position)
		ORDER BY original_url, position
		ON CONFLICT (original_url) DO NOTHING
	`, candidateIDs, originalURLs)
	if uniqueViolation(err, shortIDConstraint) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("insert URL batch: %w", err)
	}

	// Use a fresh snapshot to read IDs committed by a concurrent insert that caused DO NOTHING.
	rows, err := tx.Query(ctx, `
		SELECT urls.short_id
		FROM unnest($1::text[]) WITH ORDINALITY AS batch(original_url, position)
		JOIN short_urls AS urls USING (original_url)
		ORDER BY batch.position
	`, originalURLs)
	if err != nil {
		return nil, false, fmt.Errorf("read saved IDs for URL batch: %w", err)
	}
	defer rows.Close()

	ids := make([]string, 0, len(mappings))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, false, fmt.Errorf("scan saved ID for URL batch: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("read saved IDs for URL batch: %w", err)
	}
	if len(ids) != len(mappings) {
		return nil, false, fmt.Errorf("read saved IDs for URL batch: got %d IDs for %d URLs", len(ids), len(mappings))
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, fmt.Errorf("commit URL batch: %w", err)
	}
	return ids, true, nil
}

func (s *PostgresStorage) Get(ctx context.Context, id string) (string, bool, error) {
	// PostgreSQL text cannot represent invalid UTF-8 or contain a NUL byte.
	if !utf8.ValidString(id) || strings.IndexByte(id, 0) >= 0 {
		return "", false, nil
	}

	ctx, cancel := context.WithTimeout(ctx, postgresQueryTimeout)
	defer cancel()

	var originalURL string
	err := s.pool.QueryRow(ctx, `
		SELECT original_url
		FROM short_urls
		WHERE short_id = $1
	`, id).Scan(&originalURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read URL from PostgreSQL: %w", err)
	}

	return originalURL, true, nil
}
