-- +goose Up
-- A URL can appear in multiple users' lists.
CREATE TABLE user_short_urls
(
    user_id      TEXT   NOT NULL,
    short_url_id BIGINT NOT NULL REFERENCES short_urls (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, short_url_id)
);

-- +goose Down
DROP TABLE user_short_urls;