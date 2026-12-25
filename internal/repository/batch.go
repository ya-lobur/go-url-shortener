package repository

import "github.com/ya-lobur/go-url-shortener/internal/model"

func hasIDConflict(urls map[string]string, mappings []model.URLMapping) bool {
	seen := make(map[string]struct{}, len(mappings))

	for _, mapping := range mappings {
		if _, exists := urls[mapping.ID]; exists {
			return true
		}
		if _, exists := seen[mapping.ID]; exists {
			return true
		}
		seen[mapping.ID] = struct{}{}
	}
	return false
}
