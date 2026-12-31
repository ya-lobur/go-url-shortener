package service_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/ya-lobur/go-url-shortener/internal/model"
	"github.com/ya-lobur/go-url-shortener/internal/repository"
	"github.com/ya-lobur/go-url-shortener/internal/service"
)

type failedStorage struct{ err error }

func (s failedStorage) Save(context.Context, model.URLMapping) (bool, error) { return false, s.err }
func (s failedStorage) SaveBatch(context.Context, []model.URLMapping) ([]string, bool, error) {
	return nil, false, s.err
}
func (s failedStorage) Get(context.Context, string) (string, bool, error) { return "", false, s.err }

func (s failedStorage) ListUserURLs(context.Context, string) ([]model.URLMapping, error) {
	return nil, s.err
}

func TestShortenAndResolve(t *testing.T) {
	s := service.New(repository.NewMemoryStorage())
	id, created, err := s.Shorten(t.Context(), "", "https://example.com/")
	require.NoError(t, err)
	require.True(t, created)
	require.NotEmpty(t, id)
	original, found, err := s.Resolve(t.Context(), id)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "https://example.com/", original)
	_, found, err = s.Resolve(t.Context(), "unknown")
	require.NoError(t, err)
	require.False(t, found)
}

func TestShortenInvalidURL(t *testing.T) {
	s := service.New(repository.NewMemoryStorage())
	for _, original := range []string{"", "not-a-url", "/relative", "ftp://example.com/", "https:///path", "https://example.com/a b", "https://example.com/\t", "https://example.com/\r", "https://example.com/\n"} {
		id, created, err := s.Shorten(t.Context(), "", original)
		require.ErrorIs(t, err, service.ErrInvalidURL)
		require.Empty(t, id)
		require.False(t, created)
	}
}

func TestShortenRequiresValidUTF8(t *testing.T) {
	s := service.New(repository.NewMemoryStorage())
	_, _, err := s.Shorten(t.Context(), "", "https://example.com/\xff")
	require.ErrorIs(t, err, service.ErrInvalidURL)

	const encodedURL = "https://example.com/%FF"
	id, created, err := s.Shorten(t.Context(), "", encodedURL)
	require.NoError(t, err)
	require.True(t, created)
	original, found, err := s.Resolve(t.Context(), id)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, encodedURL, original)
}

func TestShortenStorageError(t *testing.T) {
	failure := errors.New("write failed")
	id, created, err := service.New(failedStorage{failure}).Shorten(t.Context(), "", "https://example.com/")
	require.ErrorIs(t, err, failure)
	require.Empty(t, id)
	require.False(t, created)
}

func TestShortenReturnsExistingIDOnURLConflict(t *testing.T) {
	conflict := fmt.Errorf("insert URL: %w", &model.URLAlreadyExistsError{ID: "existing"})
	id, created, err := service.New(failedStorage{conflict}).Shorten(t.Context(), "", "https://example.com/")
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, "existing", id)
}

func TestConcurrentShorten(t *testing.T) {
	const requests = 100
	type result struct {
		id      string
		created bool
		err     error
	}

	s := service.New(repository.NewMemoryStorage())
	var wg sync.WaitGroup
	results := make(chan result, requests)
	for range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, created, err := s.Shorten(t.Context(), "", "https://example.com/")
			results <- result{id: id, created: created, err: err}
		}()
	}
	wg.Wait()
	close(results)

	created, reused := 0, 0
	seen := make(map[string]struct{})
	for result := range results {
		require.NoError(t, result.err)
		require.NotEmpty(t, result.id)
		seen[result.id] = struct{}{}
		if result.created {
			created++
		} else {
			reused++
		}
	}
	require.Equal(t, 1, created)
	require.Equal(t, requests-1, reused)
	require.Len(t, seen, 1)
}
