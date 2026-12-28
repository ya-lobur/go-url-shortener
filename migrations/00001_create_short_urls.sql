-- +goose Up
CREATE TABLE short_urls
(
    short_id     TEXT COLLATE "C" PRIMARY KEY,
    original_url TEXT NOT NULL
);

-- +goose Down
DROP TABLE short_urls;
