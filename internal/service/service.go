package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/ya-lobur/go-url-shortener/internal/model"
)

var ErrInvalidURL = errors.New("invalid URL")

var errIDAttemptsExhausted = errors.New("URL identifier generation attempts exhausted")

// Storage stores URL mappings by short ID.
type Storage interface {
	// Save atomically stores the mapping or links the user to an existing original URL.
	// An existing original URL is reported as a *model.URLAlreadyExistsError.
	// An occupied candidate ID for a new URL returns false, nil.
	Save(ctx context.Context, mapping model.URLMapping) (bool, error)
	// SaveBatch stores mappings and user associations atomically and returns IDs in input order.
	// Repeated original URLs share the previously stored or first newly assigned ID.
	// An ID collision leaves storage unchanged and returns nil, false, nil.
	SaveBatch(ctx context.Context, mappings []model.URLMapping) (ids []string, ok bool, err error)
	// Get returns an empty string, false, and nil if the ID does not exist.
	Get(ctx context.Context, id string) (string, bool, error)
	ListUserURLs(ctx context.Context, userID string) ([]model.URLMapping, error)
}

const (
	idLength      = 8
	idAlphabet    = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	maxIDAttempts = 10
)

type Service struct {
	storage    Storage
	generateID func() (string, error)
}

func New(storage Storage) *Service {
	return &Service{storage: storage, generateID: randomID}
}

func randomID() (string, error) {
	var id [idLength]byte
	limit := big.NewInt(int64(len(idAlphabet)))
	for i := range id {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		id[i] = idAlphabet[n.Int64()]
	}
	return string(id[:]), nil
}

// Shorten returns the stored ID and whether a new short link was created.
func (s *Service) Shorten(ctx context.Context, userID, originalURL string) (string, bool, error) {
	if !validURL(originalURL) {
		return "", false, ErrInvalidURL
	}
	for range maxIDAttempts {
		id, err := s.generateID()
		if err != nil {
			return "", false, fmt.Errorf("generate URL identifier: %w", err)
		}
		saved, err := s.storage.Save(ctx, model.URLMapping{ID: id, OriginalURL: originalURL, UserID: userID})
		if err != nil {
			if conflict, ok := errors.AsType[*model.URLAlreadyExistsError](err); ok {
				return conflict.ID, false, nil
			}
			return "", false, fmt.Errorf("save URL: %w", err)
		}
		if saved {
			return id, true, nil
		}
	}
	return "", false, errIDAttemptsExhausted
}

// ShortenBatch returns short identifiers in the same order as the input URLs.
func (s *Service) ShortenBatch(ctx context.Context, userID string, originalURLs []string) ([]string, error) {
	if len(originalURLs) == 0 {
		return nil, nil
	}

	mappings := make([]model.URLMapping, len(originalURLs))
	for i, originalURL := range originalURLs {
		if !validURL(originalURL) {
			return nil, ErrInvalidURL
		}
		mappings[i] = model.URLMapping{OriginalURL: originalURL, UserID: userID}
	}

	for range maxIDAttempts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for i := range mappings {
			id, err := s.generateID()
			if err != nil {
				return nil, fmt.Errorf("generate URL identifier: %w", err)
			}
			mappings[i].ID = id
		}
		ids, ok, err := s.storage.SaveBatch(ctx, mappings)
		if err != nil {
			return nil, fmt.Errorf("save URL batch: %w", err)
		}
		if ok {
			return ids, nil
		}
	}
	return nil, errIDAttemptsExhausted
}

func validURL(originalURL string) bool {
	if !utf8.ValidString(originalURL) || strings.ContainsAny(originalURL, " \t\r\n") {
		return false
	}

	parsed, err := url.ParseRequestURI(originalURL)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func (s *Service) Resolve(ctx context.Context, id string) (string, bool, error) {
	return s.storage.Get(ctx, id)
}

func (s *Service) ListUserURLs(ctx context.Context, userID string) ([]model.URLMapping, error) {
	return s.storage.ListUserURLs(ctx, userID)
}
