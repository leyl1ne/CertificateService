package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	certificatetypemodel "github.com/leyl1ne/CertificateService/internal/model/certificatetype"
)

func (r *Repository) CreateCertificateType(ctx context.Context, ct certificatetypemodel.CertificateType) (*certificatetypemodel.CertificateType, error) {
	const op = "repository.postgres.CreateCertificateType"

	const query = `
		INSERT INTO certificate_types (id, code, name, description, is_active, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, code, name, description, is_active, created_at
	`

	var created certificatetypemodel.CertificateType

	err := r.querier(ctx).QueryRow(
		ctx,
		query,
		ct.ID,
		ct.Code,
		ct.Name,
		ct.Description,
		ct.IsActive,
		ct.CreatedAt,
	).Scan(
		&created.ID,
		&created.Code,
		&created.Name,
		&created.Description,
		&created.IsActive,
		&created.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("%s: %w", op, certificatetypemodel.ErrTypeAlreadyExists)
		}
		return nil, fmt.Errorf("%s: query row: %w", op, err)
	}

	return &created, nil
}

func (r *Repository) GetCertificateTypeByCode(ctx context.Context, code string) (*certificatetypemodel.CertificateType, error) {
	const op = "repository.postgres.GetCertificateTypeByCode"

	const query = `
		SELECT id, code, name, description, is_active, created_at
		FROM certificate_types
		WHERE code = $1
	`

	var ct certificatetypemodel.CertificateType

	err := r.querier(ctx).QueryRow(ctx, query, code).Scan(
		&ct.ID,
		&ct.Code,
		&ct.Name,
		&ct.Description,
		&ct.IsActive,
		&ct.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%s: %w", op, certificatetypemodel.ErrTypeNotFound)
		}
		return nil, fmt.Errorf("%s: query row: %w", op, err)
	}

	return &ct, nil
}

func (r *Repository) ListCertificateTypes(ctx context.Context) ([]certificatetypemodel.CertificateType, error) {
	const op = "repository.postgres.ListCertificateTypes"

	const query = `
		SELECT id, code, name, description, is_active, created_at
		FROM certificate_types
		ORDER BY code ASC
	`

	rows, err := r.querier(ctx).Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("%s: query: %w", op, err)
	}
	defer rows.Close()

	types := make([]certificatetypemodel.CertificateType, 0)
	for rows.Next() {
		var ct certificatetypemodel.CertificateType
		if err := rows.Scan(
			&ct.ID,
			&ct.Code,
			&ct.Name,
			&ct.Description,
			&ct.IsActive,
			&ct.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, err)
		}
		types = append(types, ct)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: rows err: %w", op, err)
	}

	return types, nil
}
