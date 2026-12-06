package repository_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/ya-lobur/go-url-shortener/internal/repository"
)

func TestSaveDoesNotOverwrite(t *testing.T) {
	s := repository.NewMemoryStorage()
	saved, err := s.Save("id", "https://first.example/")
	require.NoError(t, err)
	require.True(t, saved)
	saved, err = s.Save("id", "https://second.example/")
	require.NoError(t, err)
	require.False(t, saved)
	original, found := s.Get("id")
	require.True(t, found)
	require.Equal(t, "https://first.example/", original)
}

func TestFileStorageRestoresAndExtendsSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage.json")
	initial := `[{"uuid":"1","short_url":"first","original_url":"https://first.example/"}]`
	require.NoError(t, os.WriteFile(path, []byte(initial), 0o600))

	storage, err := repository.NewFileStorage(path)
	require.NoError(t, err)

	saved, err := storage.Save("first", "https://another.example/")
	require.NoError(t, err)
	require.False(t, saved)
	saved, err = storage.Save("second", "https://second.example/")
	require.NoError(t, err)
	require.True(t, saved)

	restored, err := repository.NewFileStorage(path)
	require.NoError(t, err)
	original, found := restored.Get("first")
	require.True(t, found)
	require.Equal(t, "https://first.example/", original)
	original, found = restored.Get("second")
	require.True(t, found)
	require.Equal(t, "https://second.example/", original)
}

func TestFileStorageFailedSaveCanBeRetried(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	path := filepath.Join(dir, "storage.json")
	storage, err := repository.NewFileStorage(path)
	require.NoError(t, err)

	saved, err := storage.Save("id", "https://example.com/")
	require.ErrorIs(t, err, os.ErrNotExist)
	require.False(t, saved)
	_, found := storage.Get("id")
	require.False(t, found)

	require.NoError(t, os.Mkdir(dir, 0o700))
	saved, err = storage.Save("id", "https://example.com/")
	require.NoError(t, err)
	require.True(t, saved)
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
		saved, err := storage.Save(record.id, record.url)
		require.Error(t, err)
		require.False(t, saved)
	}
	_, err = os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)
}
