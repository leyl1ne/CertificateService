package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
)

func (r *Repository) CreateProductLink(ctx context.Context, link certificatemodel.ProductLink) (*certificatemodel.ProductLink, error) {
	const op = "repository.postgres.CreateProductLink"

	const query = `
		INSERT INTO certificate_products (id, certificate_id, product_id, category_id, created_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, certificate_id, product_id, category_id, created_at
	`

	var created certificatemodel.ProductLink
	err := r.querier(ctx).QueryRow(
		ctx,
		query,
		link.ID,
		link.CertificateID,
		link.ProductID,
		link.CategoryID,
		link.CreatedAt,
	).Scan(
		&created.ID,
		&created.CertificateID,
		&created.ProductID,
		&created.CategoryID,
		&created.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return nil, fmt.Errorf("%s: %w", op, certificatemodel.ErrLinkAlreadyExists)
			case "23503":
				return nil, fmt.Errorf("%s: %w", op, certificatemodel.ErrCertificateNotFound)
			}
		}
		return nil, fmt.Errorf("%s: query row: %w", op, err)
	}

	return &created, nil
}

func (r *Repository) ProductLinkExists(ctx context.Context, certificateID uuid.UUID, productID, categoryID *uuid.UUID) (bool, error) {
	const op = "repository.postgres.ProductLinkExists"

	if productID != nil {
		const query = `
			SELECT EXISTS(
				SELECT 1 FROM certificate_products
				WHERE certificate_id = $1 AND product_id = $2
			)
		`
		var exists bool
		if err := r.querier(ctx).QueryRow(ctx, query, certificateID, *productID).Scan(&exists); err != nil {
			return false, fmt.Errorf("%s: query product link: %w", op, err)
		}
		if exists {
			return true, nil
		}
	}

	if categoryID != nil {
		const query = `
			SELECT EXISTS(
				SELECT 1 FROM certificate_products
				WHERE certificate_id = $1 AND category_id = $2
			)
		`
		var exists bool
		if err := r.querier(ctx).QueryRow(ctx, query, certificateID, *categoryID).Scan(&exists); err != nil {
			return false, fmt.Errorf("%s: query category link: %w", op, err)
		}
		if exists {
			return true, nil
		}
	}

	return false, nil
}

func (r *Repository) ListProductLinksByCertificate(ctx context.Context, certificateID uuid.UUID) ([]certificatemodel.ProductLink, error) {
	const op = "repository.postgres.ListProductLinksByCertificate"

	const query = `
		SELECT id, certificate_id, product_id, category_id, created_at
		FROM certificate_products
		WHERE certificate_id = $1
		ORDER BY created_at ASC
	`

	rows, err := r.querier(ctx).Query(ctx, query, certificateID)
	if err != nil {
		return nil, fmt.Errorf("%s: query: %w", op, err)
	}
	defer rows.Close()

	links := make([]certificatemodel.ProductLink, 0)
	for rows.Next() {
		var l certificatemodel.ProductLink
		if err := rows.Scan(
			&l.ID,
			&l.CertificateID,
			&l.ProductID,
			&l.CategoryID,
			&l.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, err)
		}
		links = append(links, l)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: rows next: %w", op, err)
	}

	return links, nil
}

// ListCertificatesByProductIDs returns the certificates linked directly to any of the given
// products, grouped by product_id (latest expiry first). Products without certificates are
// absent from the map. The whole batch is fetched with a single query.
func (r *Repository) ListCertificatesByProductIDs(ctx context.Context, productIDs []uuid.UUID) (map[uuid.UUID][]certificatemodel.Certificate, error) {
	const op = "repository.postgres.ListCertificatesByProductIDs"

	grouped := make(map[uuid.UUID][]certificatemodel.Certificate, len(productIDs))
	if len(productIDs) == 0 {
		return grouped, nil
	}

	placeholders := make([]string, 0, len(productIDs))
	args := make([]any, 0, len(productIDs))
	for i, id := range productIDs {
		placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
		args = append(args, id)
	}

	query := fmt.Sprintf(`
		SELECT cp.product_id, %s
		FROM certificate_products cp
		INNER JOIN certificates c ON c.id = cp.certificate_id
		WHERE cp.product_id IN (%s)
		ORDER BY c.expires_at DESC, c.created_at DESC
	`, selectCertificateColumns("c."), strings.Join(placeholders, ", "))

	rows, err := r.querier(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: query: %w", op, err)
	}
	defer rows.Close()

	for rows.Next() {
		var productID uuid.UUID
		var c certificatemodel.Certificate
		s := newCertificateScanner(&c)

		if err := rows.Scan(append([]any{&productID}, s.targets()...)...); err != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, err)
		}
		s.finish()

		grouped[productID] = append(grouped[productID], c)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: rows next: %w", op, err)
	}

	return grouped, nil
}
