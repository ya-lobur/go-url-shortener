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
	// Save atomically inserts a mapping and returns false, nil if the ID is occupied.
	Save(ctx context.Context, id, originalURL string) (bool, error)
	// SaveBatch inserts all mappings atomically. An ID collision leaves storage unchanged and returns false, nil.
	SaveBatch(ctx context.Context, mappings []model.URLMapping) (bool, error)
	// Get returns an empty string, false, and nil if the ID does not exist.
	Get(ctx context.Context, id string) (string, bool, error)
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

func (s *Service) Shorten(ctx context.Context, originalURL string) (string, error) {
	if !validURL(originalURL) {
		return "", ErrInvalidURL
	}
	for range maxIDAttempts {
		id, err := s.generateID()
		if err != nil {
			return "", fmt.Errorf("generate URL identifier: %w", err)
		}
		saved, err := s.storage.Save(ctx, id, originalURL)
		if err != nil {
			return "", fmt.Errorf("save URL: %w", err)
		}
		if saved {
			return id, nil
		}
	}
	return "", errIDAttemptsExhausted
}

// ShortenBatch returns short identifiers in the same order as the input URLs.
func (s *Service) ShortenBatch(ctx context.Context, originalURLs []string) ([]string, error) {
	if len(originalURLs) == 0 {
		return nil, nil
	}

	mappings := make([]model.URLMapping, len(originalURLs))
	for i, originalURL := range originalURLs {
		if !validURL(originalURL) {
			return nil, ErrInvalidURL
		}
		mappings[i].OriginalURL = originalURL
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
		saved, err := s.storage.SaveBatch(ctx, mappings)
		if err != nil {
			return nil, fmt.Errorf("save URL batch: %w", err)
		}
		if saved {
			ids := make([]string, len(mappings))
			for i, mapping := range mappings {
				ids[i] = mapping.ID
			}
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
