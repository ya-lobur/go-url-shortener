package repository

import (
	"context"
	"sync"

	"github.com/ya-lobur/go-url-shortener/internal/model"
)

// MemoryStorage keeps URL mappings for the lifetime of the process.
type MemoryStorage struct {
	mu            sync.Mutex
	urls          map[string]string
	idsByOriginal map[string]string
}

func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{
		urls:          make(map[string]string),
		idsByOriginal: make(map[string]string),
	}
}

func (s *MemoryStorage) Save(_ context.Context, id, originalURL string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if existingID, exists := s.idsByOriginal[originalURL]; exists {
		return false, &model.URLAlreadyExistsError{ID: existingID}
	}
	ids := s.saveBatchLocked([]model.URLMapping{{ID: id, OriginalURL: originalURL}})
	return ids != nil, nil
}

func (s *MemoryStorage) SaveBatch(_ context.Context, mappings []model.URLMapping) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.saveBatchLocked(mappings), nil
}

func (s *MemoryStorage) saveBatchLocked(mappings []model.URLMapping) []string {
	ids, newMappings := planBatch(s.urls, s.idsByOriginal, mappings)
	for _, mapping := range newMappings {
		s.urls[mapping.ID] = mapping.OriginalURL
		s.idsByOriginal[mapping.OriginalURL] = mapping.ID
	}
	return ids
}

func (s *MemoryStorage) Get(_ context.Context, id string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	originalURL, ok := s.urls[id]
	return originalURL, ok, nil
}
