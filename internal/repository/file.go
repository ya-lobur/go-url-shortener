package repository

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"unicode/utf8"

	"github.com/ya-lobur/go-url-shortener/internal/model"
)

type fileRecord struct {
	UUID        string `json:"uuid"`
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

// FileStorage keeps a JSON snapshot on disk and an in-memory index for lookups.
type FileStorage struct {
	mu      sync.RWMutex
	path    string
	records []fileRecord
	urls    map[string]string
}

func NewFileStorage(path string) (*FileStorage, error) {
	if path == "" {
		return nil, errors.New("file storage path is empty")
	}

	storage := &FileStorage{path: path, urls: make(map[string]string)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return storage, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read URL storage: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return storage, nil
	}

	if err := json.Unmarshal(data, &storage.records); err != nil {
		return nil, fmt.Errorf("decode URL storage %q: %w", path, err)
	}
	if storage.records == nil {
		return nil, fmt.Errorf("decode URL storage %q: expected a JSON array", path)
	}

	for i, record := range storage.records {
		if record.UUID == "" || record.ShortURL == "" || record.OriginalURL == "" {
			return nil, fmt.Errorf("decode URL storage %q: record %d has missing fields", path, i+1)
		}
		if _, exists := storage.urls[record.ShortURL]; exists {
			return nil, fmt.Errorf("decode URL storage %q: duplicate short ID %q", path, record.ShortURL)
		}
		storage.urls[record.ShortURL] = record.OriginalURL
	}
	return storage, nil
}

func (s *FileStorage) Save(ctx context.Context, id, originalURL string) (bool, error) {
	ids, err := s.SaveBatch(ctx, []model.URLMapping{{ID: id, OriginalURL: originalURL}})
	return ids != nil, err
}

func (s *FileStorage) SaveBatch(_ context.Context, mappings []model.URLMapping) ([]string, error) {
	if len(mappings) == 0 {
		return []string{}, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if hasIDConflict(s.urls, mappings) {
		return nil, nil
	}

	records := slices.Grow(s.records, len(mappings))
	for _, mapping := range mappings {
		if mapping.ID == "" || mapping.OriginalURL == "" || !utf8.ValidString(mapping.ID) || !utf8.ValidString(mapping.OriginalURL) {
			return nil, errors.New("short ID and original URL must be non-empty UTF-8 strings")
		}
		records = append(records, fileRecord{
			UUID:        rand.Text(),
			ShortURL:    mapping.ID,
			OriginalURL: mapping.OriginalURL,
		})
	}
	if err := writeSnapshot(s.path, records); err != nil {
		return nil, fmt.Errorf("save URL storage %q: %w", s.path, err)
	}

	s.records = records
	ids := make([]string, len(mappings))
	for i, mapping := range mappings {
		s.urls[mapping.ID] = mapping.OriginalURL
		ids[i] = mapping.ID
	}
	return ids, nil
}

func (s *FileStorage) Get(_ context.Context, id string) (string, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	originalURL, ok := s.urls[id]
	return originalURL, ok, nil
}

func writeSnapshot(path string, records []fileRecord) error {
	// Rename within the destination directory so readers see a complete snapshot.
	file, err := os.CreateTemp(filepath.Dir(path), ".shortener-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()

	if err := json.NewEncoder(file).Encode(records); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
