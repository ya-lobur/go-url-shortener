package repository

import "github.com/ya-lobur/go-url-shortener/internal/model"

// planBatch resolves every input position and selects only mappings that need to be stored.
// A short ID collision among the new mappings returns ok set to false.
func planBatch[T any](urls map[string]T, idsByOriginal map[string]string, mappings []model.URLMapping) ([]string, []model.URLMapping, bool) {
	ids := make([]string, len(mappings))
	var newMappings []model.URLMapping
	newIDsByOriginal := make(map[string]string)
	newIDs := make(map[string]struct{})

	for i, mapping := range mappings {
		id, exists := idsByOriginal[mapping.OriginalURL]
		if !exists {
			id, exists = newIDsByOriginal[mapping.OriginalURL]
		}
		if exists {
			ids[i] = id
			continue
		}

		if _, exists := urls[mapping.ID]; exists {
			return nil, nil, false
		}
		if _, exists := newIDs[mapping.ID]; exists {
			return nil, nil, false
		}
		newIDs[mapping.ID] = struct{}{}
		newIDsByOriginal[mapping.OriginalURL] = mapping.ID
		newMappings = append(newMappings, mapping)
		ids[i] = mapping.ID
	}
	return ids, newMappings, true
}
