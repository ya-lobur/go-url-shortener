package repository

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/ya-lobur/go-url-shortener/internal/model"
)

// MemoryStorage keeps URL mappings for the lifetime of the process.
type MemoryStorage struct {
	mu            sync.Mutex
	urls          map[string]string
	idsByOriginal map[string]string
	idsByUser     map[string]map[string]struct{}
}

func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{
		urls:          make(map[string]string),
		idsByOriginal: make(map[string]string),
		idsByUser:     make(map[string]map[string]struct{}),
	}
}

func (s *MemoryStorage) Save(_ context.Context, mapping model.URLMapping) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	existingID, exists := s.idsByOriginal[mapping.OriginalURL]
	_, ok := s.saveBatchLocked([]model.URLMapping{mapping})
	if exists {
		return false, &model.URLAlreadyExistsError{ID: existingID}
	}
	return ok, nil
}

func (s *MemoryStorage) SaveBatch(_ context.Context, mappings []model.URLMapping) ([]string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ids, ok := s.saveBatchLocked(mappings)
	return ids, ok, nil
}

func (s *MemoryStorage) saveBatchLocked(mappings []model.URLMapping) ([]string, bool) {
	ids, newMappings, ok := planBatch(s.urls, s.idsByOriginal, mappings)
	if !ok {
		return nil, false
	}
	for _, mapping := range newMappings {
		s.urls[mapping.ID] = mapping.OriginalURL
		s.idsByOriginal[mapping.OriginalURL] = mapping.ID
	}
	for i, mapping := range mappings {
		if mapping.UserID == "" {
			continue
		}
		if s.idsByUser[mapping.UserID] == nil {
			s.idsByUser[mapping.UserID] = make(map[string]struct{})
		}
		s.idsByUser[mapping.UserID][ids[i]] = struct{}{}
	}
	return ids, true
}

func (s *MemoryStorage) Get(_ context.Context, id string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	originalURL, ok := s.urls[id]
	return originalURL, ok, nil
}

func (s *MemoryStorage) ListUserURLs(_ context.Context, userID string) ([]model.URLMapping, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var matches []model.URLMapping
	for _, id := range slices.Sorted(maps.Keys(s.idsByUser[userID])) {
		matches = append(matches, model.URLMapping{ID: id, OriginalURL: s.urls[id], UserID: userID})
	}
	return matches, nil
}
