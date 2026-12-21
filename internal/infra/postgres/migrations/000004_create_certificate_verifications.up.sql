CREATE TABLE IF NOT EXISTS certificate_verifications (
    id                  UUID PRIMARY KEY,

    certificate_id      UUID NOT NULL,

    verification_method TEXT NOT NULL
        CHECK (verification_method IN ('manual', 'registry_lookup')),

    verified_by         UUID,
    result              TEXT NOT NULL
        CHECK (result IN ('verified', 'rejected', 'error')),

    details             TEXT,
    registry_response   JSONB,

    latency_ms          INT,

    at                  TIMESTAMP NOT NULL DEFAULT now(),

    CONSTRAINT fk_verif_certificate
        FOREIGN KEY (certificate_id)
        REFERENCES certificates(id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_verif_certificate_id ON certificate_verifications(certificate_id);
CREATE INDEX IF NOT EXISTS idx_verif_at             ON certificate_verifications(at);
