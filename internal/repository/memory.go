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
	ids, err := s.SaveBatch(ctx, []model.URLMapping{{ID: id, OriginalURL: originalURL}})
	return ids != nil, err
}

func (s *MemoryStorage) SaveBatch(_ context.Context, mappings []model.URLMapping) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if hasIDConflict(s.urls, mappings) {
		return nil, nil
	}
	ids := make([]string, len(mappings))
	for i, mapping := range mappings {
		s.urls[mapping.ID] = mapping.OriginalURL
		ids[i] = mapping.ID
	}
	return ids, nil
}

func (s *MemoryStorage) Get(_ context.Context, id string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	originalURL, ok := s.urls[id]
	return originalURL, ok, nil
}
