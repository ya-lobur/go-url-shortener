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

func (s failedStorage) Save(context.Context, string, string) (bool, error) { return false, s.err }
func (s failedStorage) SaveBatch(context.Context, []model.URLMapping) ([]string, error) {
	return nil, s.err
}
func (s failedStorage) Get(context.Context, string) (string, bool, error) { return "", false, s.err }

func TestShortenAndResolve(t *testing.T) {
	s := service.New(repository.NewMemoryStorage())
	id, err := s.Shorten(t.Context(), "https://example.com/")
	require.NoError(t, err)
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
		_, err := s.Shorten(t.Context(), original)
		require.ErrorIs(t, err, service.ErrInvalidURL)
	}
}

func TestShortenRequiresValidUTF8(t *testing.T) {
	s := service.New(repository.NewMemoryStorage())
	_, err := s.Shorten(t.Context(), "https://example.com/\xff")
	require.ErrorIs(t, err, service.ErrInvalidURL)

	const encodedURL = "https://example.com/%FF"
	id, err := s.Shorten(t.Context(), encodedURL)
	require.NoError(t, err)
	original, found, err := s.Resolve(t.Context(), id)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, encodedURL, original)
}

func TestShortenStorageError(t *testing.T) {
	failure := errors.New("write failed")
	_, err := service.New(failedStorage{failure}).Shorten(t.Context(), "https://example.com/")
	require.ErrorIs(t, err, failure)
}

func TestShortenReturnsExistingIDOnURLConflict(t *testing.T) {
	conflict := fmt.Errorf("insert URL: %w", &model.URLAlreadyExistsError{ID: "existing"})
	id, err := service.New(failedStorage{conflict}).Shorten(t.Context(), "https://example.com/")
	require.ErrorIs(t, err, service.ErrURLAlreadyExists)
	require.Equal(t, "existing", id)
}

func TestConcurrentShorten(t *testing.T) {
	const requests = 100
	type result struct {
		id  string
		err error
	}

	s := service.New(repository.NewMemoryStorage())
	var wg sync.WaitGroup
	results := make(chan result, requests)
	for range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, err := s.Shorten(t.Context(), "https://example.com/")
			results <- result{id: id, err: err}
		}()
	}
	wg.Wait()
	close(results)

	created, conflicts := 0, 0
	seen := make(map[string]struct{})
	for result := range results {
		require.NotEmpty(t, result.id)
		seen[result.id] = struct{}{}
		if result.err == nil {
			created++
		} else {
			require.ErrorIs(t, result.err, service.ErrURLAlreadyExists)
			conflicts++
		}
	}
	require.Equal(t, 1, created)
	require.Equal(t, requests-1, conflicts)
	require.Len(t, seen, 1)
}
