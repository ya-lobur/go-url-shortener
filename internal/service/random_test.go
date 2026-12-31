package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/ya-lobur/go-url-shortener/internal/model"
	"github.com/ya-lobur/go-url-shortener/internal/repository"
)

func TestRandomIDFormat(t *testing.T) {
	s := New(repository.NewMemoryStorage())
	for i := range 100 {
		id, created, err := s.Shorten(t.Context(), "", fmt.Sprintf("https://example.com/%d", i))
		require.NoError(t, err)
		require.True(t, created)
		require.Regexp(t, `^[0-9a-zA-Z]{8}$`, id)
	}
}

func TestCollisionRetry(t *testing.T) {
	storage := repository.NewMemoryStorage()
	saved, err := storage.Save(t.Context(), model.URLMapping{ID: "occupied", OriginalURL: "https://first.example/"})
	require.NoError(t, err)
	require.True(t, saved)
	s := New(storage)
	calls := 0
	s.generateID = func() (string, error) {
		calls++
		if calls == 1 {
			return "occupied", nil
		}
		return "available", nil
	}
	id, created, err := s.Shorten(t.Context(), "", "https://second.example/")
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, "available", id)
	require.Equal(t, 2, calls)
	original, found, err := s.Resolve(t.Context(), "occupied")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "https://first.example/", original)
	original, found, err = s.Resolve(t.Context(), id)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "https://second.example/", original)
}

func TestCollisionLimit(t *testing.T) {
	storage := repository.NewMemoryStorage()
	_, err := storage.Save(t.Context(), model.URLMapping{ID: "occupied", OriginalURL: "https://first.example/"})
	require.NoError(t, err)
	s := New(storage)
	calls := 0
	s.generateID = func() (string, error) { calls++; return "occupied", nil }
	id, created, err := s.Shorten(t.Context(), "", "https://second.example/")
	require.Error(t, err)
	require.False(t, created)
	require.Empty(t, id)
	require.Equal(t, 10, calls)
}

func TestShortenBatchRetriesCollision(t *testing.T) {
	storage := repository.NewMemoryStorage()
	saved, err := storage.Save(t.Context(), model.URLMapping{ID: "occupied", OriginalURL: "https://previous.example/"})
	require.NoError(t, err)
	require.True(t, saved)

	s := New(storage)
	candidates := []string{"discarded", "occupied", "first", "second"}
	s.generateID = func() (string, error) {
		require.NotEmpty(t, candidates)
		id := candidates[0]
		candidates = candidates[1:]
		return id, nil
	}
	originalURLs := []string{"https://first.example/", "https://second.example/"}
	ids, err := s.ShortenBatch(t.Context(), "", originalURLs)
	require.NoError(t, err)
	require.Equal(t, []string{"first", "second"}, ids)
	for i, id := range ids {
		originalURL, found, err := s.Resolve(t.Context(), id)
		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, originalURLs[i], originalURL)
	}
	_, found, err := s.Resolve(t.Context(), "discarded")
	require.NoError(t, err)
	require.False(t, found)
}

func TestShortenBatchValidatesAllURLsBeforeSaving(t *testing.T) {
	storage := &countingStorage{}
	s := New(storage)
	ids, err := s.ShortenBatch(t.Context(), "", []string{"https://example.com/", "/relative"})
	require.ErrorIs(t, err, ErrInvalidURL)
	require.Empty(t, ids)
	require.Zero(t, storage.calls)
}

type countingStorage struct {
	calls int
	err   error
}

func (s *countingStorage) Save(context.Context, model.URLMapping) (bool, error) {
	s.calls++
	return false, s.err
}

func (s *countingStorage) SaveBatch(context.Context, []model.URLMapping) ([]string, bool, error) {
	s.calls++
	return nil, false, s.err
}

func (s *countingStorage) Get(context.Context, string) (string, bool, error) {
	return "", false, nil
}

func (s *countingStorage) ListUserURLs(context.Context, string) ([]model.URLMapping, error) {
	return nil, nil
}

func TestGeneratorFailure(t *testing.T) {
	storage := &countingStorage{}
	s := New(storage)
	failure := errors.New("entropy unavailable")
	calls := 0
	s.generateID = func() (string, error) { calls++; return "", failure }
	id, created, err := s.Shorten(t.Context(), "", "https://example.com/")
	require.ErrorIs(t, err, failure)
	require.False(t, created)
	require.Empty(t, id)
	require.Equal(t, 1, calls)
	require.Zero(t, storage.calls)
}

func TestStorageFailureDoesNotRetry(t *testing.T) {
	failure := errors.New("write failed")
	storage := &countingStorage{err: failure}
	s := New(storage)
	calls := 0
	s.generateID = func() (string, error) { calls++; return "abcdefgh", nil }
	id, created, err := s.Shorten(t.Context(), "", "https://example.com/")
	require.ErrorIs(t, err, failure)
	require.False(t, created)
	require.Empty(t, id)
	require.Equal(t, 1, calls)
	require.Equal(t, 1, storage.calls)
}
