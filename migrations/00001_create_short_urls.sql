-- +goose Up
CREATE TABLE short_urls
(
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    short_id     TEXT COLLATE "C" NOT NULL,
    original_url TEXT NOT NULL,
    CONSTRAINT short_urls_short_id_key UNIQUE (short_id)
);

-- +goose Down
DROP TABLE short_urls;
