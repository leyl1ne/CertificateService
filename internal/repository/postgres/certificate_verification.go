package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
)

func (r *Repository) CreateVerification(ctx context.Context, v certificatemodel.Verification) (*certificatemodel.Verification, error) {
	const op = "repository.postgres.CreateVerification"

	var registryResponse any
	if len(v.RegistryResponse) > 0 {
		registryResponse = string(v.RegistryResponse)
	}

	const query = `
		INSERT INTO certificate_verifications (
			id, certificate_id, verification_method, verified_by, result, details, registry_response, latency_ms, at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9)
		RETURNING id, certificate_id, verification_method, verified_by, result, details, registry_response, latency_ms, at
	`

	var created certificatemodel.Verification
	err := scanVerificationColumns(
		r.querier(ctx).QueryRow(
			ctx,
			query,
			v.ID,
			v.CertificateID,
			string(v.Method),
			v.VerifiedBy,
			string(v.Result),
			v.Details,
			registryResponse,
			v.LatencyMs,
			v.At,
		),
		&created,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return nil, fmt.Errorf("%s: %w", op, certificatemodel.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: query row: %w", op, err)
	}

	return &created, nil
}

func (r *Repository) ListVerificationsByCertificate(ctx context.Context, certificateID uuid.UUID) ([]certificatemodel.Verification, error) {
	const op = "repository.postgres.ListVerificationsByCertificate"

	const query = `
		SELECT id, certificate_id, verification_method, verified_by, result, details, registry_response, latency_ms, at
		FROM certificate_verifications
		WHERE certificate_id = $1
		ORDER BY at DESC
	`

	rows, err := r.querier(ctx).Query(ctx, query, certificateID)
	if err != nil {
		return nil, fmt.Errorf("%s: query: %w", op, err)
	}
	defer rows.Close()

	verifications := make([]certificatemodel.Verification, 0)
	for rows.Next() {
		var v certificatemodel.Verification
		if err := scanVerificationColumns(rows, &v); err != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, err)
		}
		verifications = append(verifications, v)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: rows err: %w", op, err)
	}

	return verifications, nil
}

// scanVerificationColumns scans a verification row into the given struct.
// TEXT columns guarded by CHECK constraints are converted explicitly to their domain types.
func scanVerificationColumns(row pgx.Row, v *certificatemodel.Verification) error {
	var method string
	var result string
	var rawResp []byte

	if err := row.Scan(
		&v.ID,
		&v.CertificateID,
		&method,
		&v.VerifiedBy,
		&result,
		&v.Details,
		&rawResp,
		&v.LatencyMs,
		&v.At,
	); err != nil {
		return err
	}

	v.Method = certificatemodel.VerificationMethod(method)
	v.Result = certificatemodel.VerificationResult(result)
	v.RegistryResponse = rawResp

	return nil
}
