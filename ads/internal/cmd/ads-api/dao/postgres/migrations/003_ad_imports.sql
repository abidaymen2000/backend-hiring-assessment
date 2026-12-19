CREATE TABLE ad_imports (
    user_id         UUID        NOT NULL,
    idempotency_key TEXT        NOT NULL CHECK (octet_length(idempotency_key) BETWEEN 1 AND 128),
    payload_hash    BYTEA       NOT NULL CHECK (octet_length(payload_hash) = 32),
    ad_ids          JSONB       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(ad_ids) = 'array'),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, idempotency_key)
);
