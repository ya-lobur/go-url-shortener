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
)

var ErrInvalidURL = errors.New("invalid URL")

// Storage stores URL mappings by short ID.
type Storage interface {
	// Save atomically inserts a mapping and returns false, nil if the ID is occupied.
	Save(ctx context.Context, id, originalURL string) (bool, error)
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
	if !utf8.ValidString(originalURL) {
		return "", ErrInvalidURL
	}
	parsed, err := url.ParseRequestURI(originalURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || strings.ContainsAny(originalURL, " \t\r\n") {
		return "", ErrInvalidURL
	}
	for attempt := 0; attempt < maxIDAttempts; attempt++ {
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
	return "", errors.New("URL identifier generation attempts exhausted")
}

func (s *Service) Resolve(ctx context.Context, id string) (string, bool, error) {
	return s.storage.Get(ctx, id)
}
