package repository

import (
	"context"
	"sync"

	"github.com/ya-lobur/go-url-shortener/internal/model"
)

// MemoryStorage keeps URL mappings for the lifetime of the process.
type MemoryStorage struct {
	mu   sync.Mutex
	urls map[string]string
}

func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{urls: make(map[string]string)}
}

func (s *MemoryStorage) Save(ctx context.Context, id, originalURL string) (bool, error) {
	return s.SaveBatch(ctx, []model.URLMapping{{ID: id, OriginalURL: originalURL}})
}

func (s *MemoryStorage) SaveBatch(_ context.Context, mappings []model.URLMapping) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if hasIDConflict(s.urls, mappings) {
		return false, nil
	}
	for _, mapping := range mappings {
		s.urls[mapping.ID] = mapping.OriginalURL
	}
	return true, nil
}

func (s *MemoryStorage) Get(_ context.Context, id string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	originalURL, ok := s.urls[id]
	return originalURL, ok, nil
}
