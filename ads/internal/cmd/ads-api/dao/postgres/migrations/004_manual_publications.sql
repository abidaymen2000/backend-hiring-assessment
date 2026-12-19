-- Events outlive ads. Deleting an ad must not restore a publication slot.
CREATE TABLE manual_ad_publications (
    ad_id        BIGINT      PRIMARY KEY,
    user_id      UUID        NOT NULL,
    published_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX manual_ad_publications_user_time
    ON manual_ad_publications (user_id, published_at);
