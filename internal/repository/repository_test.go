package repository_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/ya-lobur/go-url-shortener/internal/model"
	"github.com/ya-lobur/go-url-shortener/internal/repository"
)

func TestSaveDoesNotOverwrite(t *testing.T) {
	s := repository.NewMemoryStorage()
	saved, err := s.Save(t.Context(), "id", "https://first.example/")
	require.NoError(t, err)
	require.True(t, saved)
	saved, err = s.Save(t.Context(), "id", "https://second.example/")
	require.NoError(t, err)
	require.False(t, saved)
	original, found, err := s.Get(t.Context(), "id")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "https://first.example/", original)
}

func TestFileStorageRestoresAndExtendsSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage.json")
	initial := `[{"uuid":"1","short_url":"first","original_url":"https://first.example/"}]`
	require.NoError(t, os.WriteFile(path, []byte(initial), 0o600))

	storage, err := repository.NewFileStorage(path)
	require.NoError(t, err)

	saved, err := storage.Save(t.Context(), "first", "https://another.example/")
	require.NoError(t, err)
	require.False(t, saved)
	saved, err = storage.Save(t.Context(), "second", "https://second.example/")
	require.NoError(t, err)
	require.True(t, saved)

	restored, err := repository.NewFileStorage(path)
	require.NoError(t, err)
	original, found, err := restored.Get(t.Context(), "first")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "https://first.example/", original)
	original, found, err = restored.Get(t.Context(), "second")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "https://second.example/", original)
}

func TestFileStorageFailedBatchCanBeRetried(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	path := filepath.Join(dir, "storage.json")
	storage, err := repository.NewFileStorage(path)
	require.NoError(t, err)

	mappings := []model.URLMapping{
		{ID: "first", OriginalURL: "https://example.com/first"},
		{ID: "second", OriginalURL: "https://example.com/second"},
	}
	ids, err := storage.SaveBatch(t.Context(), mappings)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.Nil(t, ids)
	for _, mapping := range mappings {
		_, found, err := storage.Get(t.Context(), mapping.ID)
		require.NoError(t, err)
		require.False(t, found)
	}

	require.NoError(t, os.Mkdir(dir, 0o700))
	ids, err = storage.SaveBatch(t.Context(), mappings)
	require.NoError(t, err)
	require.Equal(t, []string{"first", "second"}, ids)
	restored, err := repository.NewFileStorage(path)
	require.NoError(t, err)
	for _, mapping := range mappings {
		originalURL, found, err := restored.Get(t.Context(), mapping.ID)
		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, mapping.OriginalURL, originalURL)
	}
}

func TestFileStorageRejectsInvalidRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage.json")
	storage, err := repository.NewFileStorage(path)
	require.NoError(t, err)

	for _, record := range []struct{ id, url string }{
		{"", "https://example.com/"},
		{"id", ""},
		{"id", "https://example.com/\xff"},
	} {
		saved, err := storage.Save(t.Context(), record.id, record.url)
		require.Error(t, err)
		require.False(t, saved)
	}
	_, err = os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)
}
