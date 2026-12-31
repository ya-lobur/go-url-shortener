package repository_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/ya-lobur/go-url-shortener/internal/model"
	"github.com/ya-lobur/go-url-shortener/internal/repository"
	"github.com/ya-lobur/go-url-shortener/internal/service"
)

func TestSaveDoesNotOverwrite(t *testing.T) {
	s := repository.NewMemoryStorage()
	saved, err := s.Save(t.Context(), model.URLMapping{ID: "id", OriginalURL: "https://first.example/"})
	require.NoError(t, err)
	require.True(t, saved)
	saved, err = s.Save(t.Context(), model.URLMapping{ID: "id", OriginalURL: "https://second.example/"})
	require.NoError(t, err)
	require.False(t, saved)
	original, found, err := s.Get(t.Context(), "id")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "https://first.example/", original)
}

func TestFileStorageRestoresAndExtendsSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage.json")
	const firstURL = "https://first.example/"
	initial := `[{"uuid":"1","short_url":"first","original_url":"https://first.example/","user_id":"legacy-user"}]`
	require.NoError(t, os.WriteFile(path, []byte(initial), 0o600))

	storage, err := repository.NewFileStorage(path)
	require.NoError(t, err)

	ids, ok, err := storage.SaveBatch(t.Context(), []model.URLMapping{{ID: "unused", OriginalURL: firstURL}})
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, []string{"first"}, ids)
	unchanged, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, initial, string(unchanged))

	saved, err := storage.Save(t.Context(), model.URLMapping{ID: "first", OriginalURL: "https://another.example/"})
	require.NoError(t, err)
	require.False(t, saved)
	owned := model.URLMapping{ID: "second", OriginalURL: "https://second.example/", UserID: "owner"}
	saved, err = storage.Save(t.Context(), owned)
	require.NoError(t, err)
	require.True(t, saved)
	ids, ok, err = storage.SaveBatch(t.Context(), []model.URLMapping{
		{ID: "candidate", OriginalURL: owned.OriginalURL, UserID: "second-user"},
		{ID: "candidate", OriginalURL: firstURL, UserID: "second-user"},
	})
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, []string{"second", "first"}, ids)

	restored, err := repository.NewFileStorage(path)
	require.NoError(t, err)
	original, found, err := restored.Get(t.Context(), "first")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, firstURL, original)
	original, found, err = restored.Get(t.Context(), "second")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "https://second.example/", original)
	urls, err := restored.ListUserURLs(t.Context(), "owner")
	require.NoError(t, err)
	require.Equal(t, []model.URLMapping{owned}, urls)
	urls, err = restored.ListUserURLs(t.Context(), "second-user")
	require.NoError(t, err)
	require.Equal(t, []model.URLMapping{
		{ID: "first", OriginalURL: firstURL, UserID: "second-user"},
		{ID: "second", OriginalURL: owned.OriginalURL, UserID: "second-user"},
	}, urls)
	urls, err = restored.ListUserURLs(t.Context(), "legacy-user")
	require.NoError(t, err)
	require.Equal(t, []model.URLMapping{{ID: "first", OriginalURL: firstURL, UserID: "legacy-user"}}, urls)
	urls, err = restored.ListUserURLs(t.Context(), "")
	require.NoError(t, err)
	require.Empty(t, urls)
	saved, err = restored.Save(t.Context(), model.URLMapping{ID: "unused", OriginalURL: firstURL})
	require.False(t, saved)
	var conflict *model.URLAlreadyExistsError
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, "first", conflict.ID)
}

func TestFileStorageRejectsDuplicateOriginalURLs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage.json")
	snapshot := `[
		{"uuid":"1","short_url":"first","original_url":"https://first.example/"},
		{"uuid":"2","short_url":"second","original_url":"https://first.example/"}
	]`
	require.NoError(t, os.WriteFile(path, []byte(snapshot), 0o600))
	_, err := repository.NewFileStorage(path)
	require.ErrorContains(t, err, "record 2 has a duplicate original URL")
}

func TestSaveEmptyBatchSucceeds(t *testing.T) {
	file, err := repository.NewFileStorage(filepath.Join(t.TempDir(), "storage.json"))
	require.NoError(t, err)
	for _, backend := range []struct {
		name    string
		storage service.Storage
	}{
		{"memory", repository.NewMemoryStorage()},
		{"file", file},
		{"postgres", &repository.PostgresStorage{}}, // An empty batch needs no database connection.
	} {
		t.Run(backend.name, func(t *testing.T) {
			ids, ok, err := backend.storage.SaveBatch(t.Context(), nil)
			require.NoError(t, err)
			require.True(t, ok)
			require.Empty(t, ids)
		})
	}
}

func TestSaveBatchReusesIDsAndRejectsCollisions(t *testing.T) {
	file, err := repository.NewFileStorage(filepath.Join(t.TempDir(), "storage.json"))
	require.NoError(t, err)
	for _, backend := range []struct {
		name    string
		storage service.Storage
	}{
		{"memory", repository.NewMemoryStorage()},
		{"file", file},
	} {
		t.Run(backend.name, func(t *testing.T) {
			const oldURL = "https://old.example/"
			first := model.URLMapping{ID: "first", OriginalURL: "https://first.example/"}
			second := model.URLMapping{ID: "second", OriginalURL: "https://second.example/"}
			saved, err := backend.storage.Save(t.Context(), model.URLMapping{ID: "occupied", OriginalURL: oldURL})
			require.NoError(t, err)
			require.True(t, saved)

			for _, conflictingID := range []string{"occupied", "first"} {
				ids, ok, err := backend.storage.SaveBatch(t.Context(), []model.URLMapping{
					first, {ID: conflictingID, OriginalURL: second.OriginalURL},
				})
				require.NoError(t, err)
				require.False(t, ok)
				require.Nil(t, ids)
				_, found, err := backend.storage.Get(t.Context(), first.ID)
				require.NoError(t, err)
				require.False(t, found)
			}

			ids, ok, err := backend.storage.SaveBatch(t.Context(), []model.URLMapping{
				first,
				{ID: second.ID, OriginalURL: oldURL},
				{ID: "occupied", OriginalURL: first.OriginalURL},
				second,
			})
			require.NoError(t, err)
			require.True(t, ok)
			require.Equal(t, []string{"first", "occupied", "first", "second"}, ids)
		})
	}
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
	ids, ok, err := storage.SaveBatch(t.Context(), mappings)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.False(t, ok)
	require.Nil(t, ids)
	for _, mapping := range mappings {
		_, found, err := storage.Get(t.Context(), mapping.ID)
		require.NoError(t, err)
		require.False(t, found)
	}

	require.NoError(t, os.Mkdir(dir, 0o700))
	ids, ok, err = storage.SaveBatch(t.Context(), mappings)
	require.NoError(t, err)
	require.True(t, ok)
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
		saved, err := storage.Save(t.Context(), model.URLMapping{ID: record.id, OriginalURL: record.url})
		require.Error(t, err)
		require.False(t, saved)
	}
	_, err = os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)
}
