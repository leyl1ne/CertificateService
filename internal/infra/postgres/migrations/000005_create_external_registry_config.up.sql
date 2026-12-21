CREATE TABLE IF NOT EXISTS external_registry_config (
    id              UUID PRIMARY KEY DEFAULT '00000000-0000-0000-0000-000000000001',
    endpoint_url    TEXT NOT NULL,
    api_key_ref     TEXT,
    is_enabled      BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at      TIMESTAMP NOT NULL DEFAULT now()
);
