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
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/ya-lobur/go-url-shortener/internal/model"
)

type fileRecord struct {
	UUID         string   `json:"uuid"`
	ShortURL     string   `json:"short_url"`
	OriginalURL  string   `json:"original_url"`
	UserIDs      []string `json:"user_ids,omitempty"`
	LegacyUserID string   `json:"user_id,omitempty"`
}

// FileStorage keeps a JSON snapshot on disk and an in-memory index for lookups.
type FileStorage struct {
	mu            sync.RWMutex
	path          string
	records       []fileRecord
	recordIndex   map[string]int
	idsByOriginal map[string]string
}

func NewFileStorage(path string) (*FileStorage, error) {
	if path == "" {
		return nil, errors.New("file storage path is empty")
	}

	storage := &FileStorage{
		path:          path,
		recordIndex:   make(map[string]int),
		idsByOriginal: make(map[string]string),
	}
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

	for i := range storage.records {
		record := &storage.records[i]
		if record.UUID == "" || record.ShortURL == "" || record.OriginalURL == "" {
			return nil, fmt.Errorf("decode URL storage %q: record %d has missing fields", path, i+1)
		}
		if _, exists := storage.recordIndex[record.ShortURL]; exists {
			return nil, fmt.Errorf("decode URL storage %q: duplicate short ID %q", path, record.ShortURL)
		}
		if _, exists := storage.idsByOriginal[record.OriginalURL]; exists {
			return nil, fmt.Errorf("decode URL storage %q: record %d has a duplicate original URL", path, i+1)
		}
		if record.LegacyUserID != "" && !slices.Contains(record.UserIDs, record.LegacyUserID) {
			record.UserIDs = append(record.UserIDs, record.LegacyUserID)
		}
		record.LegacyUserID = ""
		storage.recordIndex[record.ShortURL] = i
		storage.idsByOriginal[record.OriginalURL] = record.ShortURL
	}
	return storage, nil
}

func (s *FileStorage) Save(_ context.Context, mapping model.URLMapping) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	existingID, exists := s.idsByOriginal[mapping.OriginalURL]
	if exists {
		mapping.ID = existingID
	}
	_, ok, err := s.saveBatchLocked([]model.URLMapping{mapping})
	if err != nil {
		return false, err
	}
	if exists {
		return false, &model.URLAlreadyExistsError{ID: existingID}
	}
	return ok, nil
}

func (s *FileStorage) SaveBatch(_ context.Context, mappings []model.URLMapping) ([]string, bool, error) {
	if len(mappings) == 0 {
		return []string{}, true, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.saveBatchLocked(mappings)
}

func (s *FileStorage) saveBatchLocked(mappings []model.URLMapping) ([]string, bool, error) {
	ids, newMappings, ok := planBatch(s.recordIndex, s.idsByOriginal, mappings)
	if !ok {
		return nil, false, nil
	}
	for _, mapping := range mappings {
		if mapping.ID == "" || mapping.OriginalURL == "" || !utf8.ValidString(mapping.ID) || !utf8.ValidString(mapping.OriginalURL) || !utf8.ValidString(mapping.UserID) {
			return nil, false, errors.New("invalid UTF-8 or empty short ID or original URL")
		}
	}

	records, changed := s.prepareSnapshot(ids, mappings, newMappings)
	if !changed {
		return ids, true, nil
	}
	if err := writeSnapshot(s.path, records); err != nil {
		return nil, false, fmt.Errorf("save URL storage %q: %w", s.path, err)
	}

	for i := len(s.records); i < len(records); i++ {
		record := records[i]
		s.recordIndex[record.ShortURL] = i
		s.idsByOriginal[record.OriginalURL] = record.ShortURL
	}
	s.records = records
	return ids, true, nil
}

// prepareSnapshot copies changed records so a failed write leaves the live snapshot intact.
func (s *FileStorage) prepareSnapshot(ids []string, mappings, newMappings []model.URLMapping) ([]fileRecord, bool) {
	records := s.records
	newIndexes := make(map[string]int, len(newMappings))
	changed := len(newMappings) > 0
	if changed {
		records = slices.Grow(slices.Clone(records), len(newMappings))
	}
	for _, mapping := range newMappings {
		newIndexes[mapping.ID] = len(records)
		records = append(records, fileRecord{UUID: rand.Text(), ShortURL: mapping.ID, OriginalURL: mapping.OriginalURL})
	}
	for i, mapping := range mappings {
		if mapping.UserID == "" {
			continue
		}
		index, exists := s.recordIndex[ids[i]]
		if !exists {
			index = newIndexes[ids[i]]
		}
		if slices.Contains(records[index].UserIDs, mapping.UserID) {
			continue
		}
		if !changed {
			records = slices.Clone(records)
			changed = true
		}
		users := slices.Clone(records[index].UserIDs)
		records[index].UserIDs = append(users, mapping.UserID)
	}
	return records, changed
}

func (s *FileStorage) Get(_ context.Context, id string) (string, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	index, ok := s.recordIndex[id]
	if !ok {
		return "", false, nil
	}
	return s.records[index].OriginalURL, true, nil
}

func (s *FileStorage) ListUserURLs(_ context.Context, userID string) ([]model.URLMapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if userID == "" {
		return nil, nil
	}
	var matches []model.URLMapping
	for _, record := range s.records {
		if slices.Contains(record.UserIDs, userID) {
			matches = append(matches, model.URLMapping{ID: record.ShortURL, OriginalURL: record.OriginalURL, UserID: userID})
		}
	}
	slices.SortFunc(matches, func(a, b model.URLMapping) int {
		return strings.Compare(a.ID, b.ID)
	})
	return matches, nil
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
