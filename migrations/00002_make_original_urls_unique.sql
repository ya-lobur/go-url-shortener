-- +goose Up
CREATE UNIQUE INDEX short_urls_original_url_uidx ON short_urls (original_url);

-- +goose Down
DROP INDEX short_urls_original_url_uidx;
