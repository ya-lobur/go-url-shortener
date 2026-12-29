-- +goose Up
LOCK TABLE short_urls IN SHARE ROW EXCLUSIVE MODE;

WITH duplicates AS (
    SELECT short_id,
           row_number() OVER (PARTITION BY original_url ORDER BY short_id) AS position
    FROM short_urls
)
DELETE FROM short_urls AS urls
USING duplicates
WHERE urls.short_id = duplicates.short_id
  AND duplicates.position > 1;

CREATE UNIQUE INDEX short_urls_original_url_uidx ON short_urls (original_url);

-- +goose Down
-- Deleted duplicate rows cannot be restored.
DROP INDEX short_urls_original_url_uidx;
