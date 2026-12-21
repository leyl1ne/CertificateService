CREATE TABLE IF NOT EXISTS certificates (
    id                UUID PRIMARY KEY,

    company_id        UUID NOT NULL,

    certificate_type  TEXT NOT NULL
        CHECK (certificate_type IN ('quality', 'safety', 'organic', 'veterinary')),

    certificate_number TEXT NOT NULL,
    issued_by         TEXT NOT NULL,
    issued_at         DATE NOT NULL,
    expires_at        DATE NOT NULL,

    status            TEXT NOT NULL DEFAULT 'self_declared'
        CHECK (status IN ('self_declared', 'verified', 'rejected', 'expired', 'revoked')),

    source            TEXT NOT NULL DEFAULT 'self_declared'
        CHECK (source IN ('self_declared', 'external_registry')),

    file_url          TEXT NOT NULL,
    file_hash         TEXT,

    verified_by       UUID,
    verified_at       TIMESTAMP,

    rejected_reason   TEXT,
    rejected_by       UUID,
    rejected_at       TIMESTAMP,

    revoked_reason    TEXT,
    revoked_by        UUID,
    revoked_at        TIMESTAMP,

    uploaded_by       UUID NOT NULL,

    created_at        TIMESTAMP NOT NULL DEFAULT now(),
    updated_at        TIMESTAMP NOT NULL DEFAULT now(),

    CONSTRAINT chk_cert_dates CHECK (expires_at > issued_at)
);

CREATE INDEX IF NOT EXISTS idx_certs_company_id        ON certificates(company_id);
CREATE INDEX IF NOT EXISTS idx_certs_status            ON certificates(status);
CREATE INDEX IF NOT EXISTS idx_certs_certificate_number ON certificates(certificate_number);
CREATE INDEX IF NOT EXISTS idx_certs_expires_at        ON certificates(expires_at);
CREATE INDEX IF NOT EXISTS idx_certs_file_hash         ON certificates(file_hash);
