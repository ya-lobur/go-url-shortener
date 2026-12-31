-- +goose Up
-- The course's wipedb drops tables one at a time in an unspecified order.
-- The foreign key prevents it from dropping short_urls before user_short_urls.
ALTER TABLE user_short_urls
    DROP CONSTRAINT user_short_urls_short_url_id_fkey;

-- +goose Down
ALTER TABLE user_short_urls
    ADD CONSTRAINT user_short_urls_short_url_id_fkey
    FOREIGN KEY (short_url_id) REFERENCES short_urls (id) ON DELETE CASCADE;
