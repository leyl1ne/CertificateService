CREATE TABLE IF NOT EXISTS certificate_products (
    id              UUID PRIMARY KEY,

    certificate_id  UUID NOT NULL,
    product_id      UUID,
    category_id     UUID,

    created_at      TIMESTAMP NOT NULL DEFAULT now(),

    CONSTRAINT fk_cp_certificate
        FOREIGN KEY (certificate_id)
        REFERENCES certificates(id)
        ON DELETE CASCADE,

    CONSTRAINT chk_cp_target
        CHECK (product_id IS NOT NULL OR category_id IS NOT NULL),

    CONSTRAINT uq_cp_cert_product UNIQUE (certificate_id, product_id),
    CONSTRAINT uq_cp_cert_category UNIQUE (certificate_id, category_id)
);

CREATE INDEX IF NOT EXISTS idx_cp_certificate_id ON certificate_products(certificate_id);
CREATE INDEX IF NOT EXISTS idx_cp_product_id    ON certificate_products(product_id);
CREATE INDEX IF NOT EXISTS idx_cp_category_id   ON certificate_products(category_id);
