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

func (s *PostgresStorage) Save(ctx context.Context, mapping model.URLMapping) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, postgresQueryTimeout)
	defer cancel()

	ids, inserted, err := s.saveMappings(ctx, []model.URLMapping{mapping})
	if err != nil || ids == nil {
		return false, err
	}
	if inserted == 0 {
		return false, &model.URLAlreadyExistsError{ID: ids[0]}
	}
	return true, nil
}

func (s *PostgresStorage) SaveBatch(ctx context.Context, mappings []model.URLMapping) ([]string, bool, error) {
	if len(mappings) == 0 {
		return []string{}, true, nil
	}
	ids, _, err := s.saveMappings(ctx, mappings)
	return ids, ids != nil, err
}

// saveMappings stores the URLs and their user associations in the same transaction.
// A collision on a candidate short ID returns nil IDs without persisting anything.
func (s *PostgresStorage) saveMappings(ctx context.Context, mappings []model.URLMapping) ([]string, int64, error) {
	candidateIDs := make([]string, len(mappings))
	originalURLs := make([]string, len(mappings))
	userIDs := make([]string, len(mappings))
	for i, mapping := range mappings {
		candidateIDs[i] = mapping.ID
		originalURLs[i] = mapping.OriginalURL
		userIDs[i] = mapping.UserID
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, 0, fmt.Errorf("begin URL transaction: %w", err)
	}
	defer func() {
		// Rollback must release the pooled connection even if the request was canceled.
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), postgresQueryTimeout)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	// Choose the first candidate ID per original URL and process URL keys in a consistent order.
	result, err := tx.Exec(ctx, `
		INSERT INTO short_urls (short_id, original_url)
		SELECT DISTINCT ON (original_url) short_id, original_url
		FROM unnest($1::text[], $2::text[]) WITH ORDINALITY AS batch(short_id, original_url, position)
		ORDER BY original_url, position
		ON CONFLICT (original_url) DO NOTHING
	`, candidateIDs, originalURLs)
	if uniqueViolation(err, shortIDConstraint) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("insert URLs: %w", err)
	}

	// Use a fresh snapshot to include URLs committed by a concurrent insert that caused DO NOTHING.
	rows, err := tx.Query(ctx, `
		WITH resolved AS (
			SELECT urls.id, urls.short_id, batch.user_id, batch.position
			FROM unnest($1::text[], $2::text[]) WITH ORDINALITY AS batch(original_url, user_id, position)
			JOIN short_urls AS urls USING (original_url)
		), linked AS (
			INSERT INTO user_short_urls (user_id, short_url_id)
			SELECT DISTINCT user_id, id FROM resolved
			WHERE user_id <> ''
			ORDER BY user_id, id
			ON CONFLICT (user_id, short_url_id) DO NOTHING
		)
		SELECT short_id FROM resolved ORDER BY position
	`, originalURLs, userIDs)
	if err != nil {
		return nil, 0, fmt.Errorf("link URLs to users: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, 0, fmt.Errorf("link URLs and read their IDs: %w", err)
	}
	if len(ids) != len(mappings) {
		return nil, 0, fmt.Errorf("read saved URL IDs: got %d IDs for %d URLs", len(ids), len(mappings))
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, fmt.Errorf("commit URLs: %w", err)
	}
	return ids, result.RowsAffected(), nil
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

func (s *PostgresStorage) ListUserURLs(ctx context.Context, userID string) ([]model.URLMapping, error) {
	if userID == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, postgresQueryTimeout)
	defer cancel()

	rows, err := s.pool.Query(ctx, `
		SELECT urls.short_id, urls.original_url, links.user_id
		FROM user_short_urls AS links
		JOIN short_urls AS urls ON urls.id = links.short_url_id
		WHERE links.user_id = $1
		ORDER BY urls.short_id
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query user URLs: %w", err)
	}
	mappings, err := pgx.CollectRows(rows, pgx.RowToStructByPos[model.URLMapping])
	if err != nil {
		return nil, fmt.Errorf("read user URLs: %w", err)
	}
	return mappings, nil
}
