package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
	certificateservice "github.com/leyl1ne/CertificateService/internal/service/certificate"
)

// certificateColumns is the canonical column list of the certificates table.
// Every SELECT uses it so that the scan order below always matches.
const certificateColumns = `
	id, company_id, certificate_type, certificate_number, issued_by, issued_at, expires_at,
	status, source, file_url, file_hash,
	verified_by, verified_at,
	rejected_reason, rejected_by, rejected_at,
	revoked_reason, revoked_by, revoked_at,
	uploaded_by, created_at, updated_at
`

// certificateScanner scans one certificate row. TEXT columns guarded by CHECK constraints
// (status, source) are read into plain strings and converted to domain types in finish.
type certificateScanner struct {
	cert   *certificatemodel.Certificate
	status string
	source string
}

func newCertificateScanner(c *certificatemodel.Certificate) *certificateScanner {
	return &certificateScanner{cert: c}
}

func (s *certificateScanner) targets() []any {
	return []any{
		&s.cert.ID,
		&s.cert.CompanyID,
		&s.cert.CertificateType,
		&s.cert.CertificateNumber,
		&s.cert.IssuedBy,
		&s.cert.IssuedAt,
		&s.cert.ExpiresAt,
		&s.status,
		&s.source,
		&s.cert.FileURL,
		&s.cert.FileHash,
		&s.cert.VerifiedBy,
		&s.cert.VerifiedAt,
		&s.cert.RejectedReason,
		&s.cert.RejectedBy,
		&s.cert.RejectedAt,
		&s.cert.RevokedReason,
		&s.cert.RevokedBy,
		&s.cert.RevokedAt,
		&s.cert.UploadedBy,
		&s.cert.CreatedAt,
		&s.cert.UpdatedAt,
	}
}

func (s *certificateScanner) finish() {
	s.cert.Status = certificatemodel.Status(s.status)
	s.cert.Source = certificatemodel.Source(s.source)
}

func scanCertificate(row pgx.Row, c *certificatemodel.Certificate) error {
	s := newCertificateScanner(c)
	if err := row.Scan(s.targets()...); err != nil {
		return err
	}
	s.finish()

	return nil
}

// selectCertificateColumns returns the certificate column list qualified with a table alias.
func selectCertificateColumns(alias string) string {
	columns := strings.Split(certificateColumns, ",")
	for i := range columns {
		columns[i] = alias + strings.TrimSpace(columns[i])
	}

	return strings.Join(columns, ", ")
}

// isCheckViolation reports whether err violates the named CHECK constraint.
func isCheckViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514" && pgErr.ConstraintName == constraint
}

func (r *Repository) CreateCertificate(ctx context.Context, cert certificatemodel.Certificate) (*certificatemodel.Certificate, error) {
	const op = "repository.postgres.CreateCertificate"

	query := fmt.Sprintf(`
		INSERT INTO certificates (
			id, company_id, certificate_type, certificate_number, issued_by, issued_at, expires_at,
			status, source, file_url, file_hash,
			verified_by, verified_at,
			rejected_reason, rejected_by, rejected_at,
			revoked_reason, revoked_by, revoked_at,
			uploaded_by, created_at, updated_at
		)
		VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11,
			$12, $13,
			$14, $15, $16,
			$17, $18, $19,
			$20, $21, $22
		)
		RETURNING %s
	`, certificateColumns)

	var created certificatemodel.Certificate
	err := scanCertificate(
		r.querier(ctx).QueryRow(
			ctx,
			query,
			cert.ID,
			cert.CompanyID,
			cert.CertificateType,
			cert.CertificateNumber,
			cert.IssuedBy,
			cert.IssuedAt,
			cert.ExpiresAt,
			string(cert.Status),
			string(cert.Source),
			cert.FileURL,
			cert.FileHash,
			cert.VerifiedBy,
			cert.VerifiedAt,
			cert.RejectedReason,
			cert.RejectedBy,
			cert.RejectedAt,
			cert.RevokedReason,
			cert.RevokedBy,
			cert.RevokedAt,
			cert.UploadedBy,
			cert.CreatedAt,
			cert.UpdatedAt,
		),
		&created,
	)
	if err != nil {
		if isCheckViolation(err, "chk_cert_dates") {
			return nil, fmt.Errorf("%s: %w", op, certificatemodel.ErrInvalidDateRange)
		}
		return nil, fmt.Errorf("%s: query row: %w", op, err)
	}

	return &created, nil
}

func (r *Repository) GetCertificateByID(ctx context.Context, id uuid.UUID) (*certificatemodel.Certificate, error) {
	const op = "repository.postgres.GetCertificateByID"

	query := fmt.Sprintf(`
		SELECT %s
		FROM certificates
		WHERE id = $1
	`, certificateColumns)

	var c certificatemodel.Certificate
	if err := scanCertificate(r.querier(ctx).QueryRow(ctx, query, id), &c); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%s: %w", op, certificatemodel.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: query row: %w", op, err)
	}

	return &c, nil
}

func (r *Repository) ListCertificates(ctx context.Context, filter certificateservice.CertificateFilter, page, limit int) (*certificateservice.CertificateListResult, error) {
	const op = "repository.postgres.ListCertificates"

	var whereClauses []string
	var args []any
	argIdx := 1

	if filter.CompanyID != nil {
		whereClauses = append(whereClauses, fmt.Sprintf("company_id = $%d", argIdx))
		args = append(args, *filter.CompanyID)
		argIdx++
	}

	if filter.Status != nil {
		whereClauses = append(whereClauses, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, string(*filter.Status))
		argIdx++
	}

	if filter.CertificateType != nil {
		whereClauses = append(whereClauses, fmt.Sprintf("certificate_type = $%d", argIdx))
		args = append(args, *filter.CertificateType)
		argIdx++
	}

	// Only certificates that are still valid today and expire within N days.
	if filter.ExpiringInDays != nil {
		whereClauses = append(whereClauses, fmt.Sprintf(
			"expires_at >= CURRENT_DATE AND expires_at <= CURRENT_DATE + ($%d::int * INTERVAL '1 day')", argIdx))
		args = append(args, *filter.ExpiringInDays)
		argIdx++
	}

	whereStr := ""
	if len(whereClauses) > 0 {
		whereStr = "WHERE " + strings.Join(whereClauses, " AND ")
	}

	// Count query
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM certificates %s", whereStr)

	var total int
	if err := r.querier(ctx).QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("%s: count query row: %w", op, err)
	}

	if page < 1 {
		page = 1
	}

	if limit < 1 {
		limit = 20
	}

	// Data query with pagination
	offset := (page - 1) * limit
	dataQuery := fmt.Sprintf(`
		SELECT %s
		FROM certificates
		%s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, certificateColumns, whereStr, argIdx, argIdx+1)

	args = append(args, limit, offset)

	rows, err := r.querier(ctx).Query(ctx, dataQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: query: %w", op, err)
	}
	defer rows.Close()

	certs := make([]certificatemodel.Certificate, 0)
	for rows.Next() {
		var c certificatemodel.Certificate
		if err := scanCertificate(rows, &c); err != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, err)
		}
		certs = append(certs, c)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: rows next: %w", op, err)
	}

	return &certificateservice.CertificateListResult{
		Certificates: certs,
		Total:        total,
	}, nil
}

// ListExpiringCertificates returns verified certificates with expires_at <= CURRENT_DATE + days,
// the most urgent first. Certificates that are already past their expiry date are included:
// they stay 'verified' in the database until the expiry job moves them to 'expired'.
func (r *Repository) ListExpiringCertificates(ctx context.Context, days int) ([]certificatemodel.Certificate, error) {
	const op = "repository.postgres.ListExpiringCertificates"

	query := fmt.Sprintf(`
		SELECT %s
		FROM certificates
		WHERE status = $1
		  AND expires_at <= CURRENT_DATE + ($2::int * INTERVAL '1 day')
		ORDER BY expires_at ASC, created_at DESC
	`, certificateColumns)

	rows, err := r.querier(ctx).Query(ctx, query, string(certificatemodel.StatusVerified), days)
	if err != nil {
		return nil, fmt.Errorf("%s: query: %w", op, err)
	}
	defer rows.Close()

	certs := make([]certificatemodel.Certificate, 0)
	for rows.Next() {
		var c certificatemodel.Certificate
		if err := scanCertificate(rows, &c); err != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, err)
		}
		certs = append(certs, c)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: rows next: %w", op, err)
	}

	return certs, nil
}

// UpdateCertificateMetadata updates editable metadata. The status guard in WHERE keeps the
// write atomic: if the certificate got verified concurrently the update affects no rows.
func (r *Repository) UpdateCertificateMetadata(ctx context.Context, id uuid.UUID, params certificateservice.UpdateCertificateParams) (*certificatemodel.Certificate, error) {
	const op = "repository.postgres.UpdateCertificateMetadata"

	var setClauses []string
	var args []any
	argIdx := 1

	if params.CertificateNumber != nil {
		setClauses = append(setClauses, fmt.Sprintf("certificate_number = $%d", argIdx))
		args = append(args, *params.CertificateNumber)
		argIdx++
	}

	if params.IssuedBy != nil {
		setClauses = append(setClauses, fmt.Sprintf("issued_by = $%d", argIdx))
		args = append(args, *params.IssuedBy)
		argIdx++
	}

	if params.IssuedAt != nil {
		setClauses = append(setClauses, fmt.Sprintf("issued_at = $%d", argIdx))
		args = append(args, *params.IssuedAt)
		argIdx++
	}

	if params.ExpiresAt != nil {
		setClauses = append(setClauses, fmt.Sprintf("expires_at = $%d", argIdx))
		args = append(args, *params.ExpiresAt)
		argIdx++
	}

	if params.FileURL != nil {
		setClauses = append(setClauses, fmt.Sprintf("file_url = $%d", argIdx))
		args = append(args, *params.FileURL)
		argIdx++
	}

	if params.FileHash != nil {
		setClauses = append(setClauses, fmt.Sprintf("file_hash = $%d", argIdx))
		args = append(args, *params.FileHash)
		argIdx++
	}

	if len(setClauses) == 0 {
		return nil, certificatemodel.ErrNothingToUpdate
	}

	setClauses = append(setClauses, "updated_at = now()")

	// WHERE id = $N
	args = append(args, id)

	query := fmt.Sprintf(`
		UPDATE certificates
		SET %s
		WHERE id = $%d AND status = $%d
		RETURNING %s
	`, strings.Join(setClauses, ", "), argIdx, argIdx+1, certificateColumns)

	args = append(args, string(certificatemodel.StatusSelfDeclared))

	var updated certificatemodel.Certificate
	if err := scanCertificate(r.querier(ctx).QueryRow(ctx, query, args...), &updated); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%s: %w", op, certificatemodel.ErrCertificateNotFound)
		}
		if isCheckViolation(err, "chk_cert_dates") {
			return nil, fmt.Errorf("%s: %w", op, certificatemodel.ErrInvalidDateRange)
		}
		return nil, fmt.Errorf("%s: query row: %w", op, err)
	}

	return &updated, nil
}

// UpdateCertificateVerification applies the result of a verification (self_declared -> verified | rejected).
// The status guard in WHERE keeps the transition atomic against concurrent verify/revoke/delete.
func (r *Repository) UpdateCertificateVerification(ctx context.Context, id uuid.UUID, params certificateservice.UpdateVerificationParams) (*certificatemodel.Certificate, error) {
	const op = "repository.postgres.UpdateCertificateVerification"

	query := fmt.Sprintf(`
		UPDATE certificates
		SET status = $2,
		    source = $3,
		    verified_by = $4,
		    verified_at = $5,
		    rejected_reason = $6,
		    rejected_by = $7,
		    rejected_at = $8,
		    updated_at = $9
		WHERE id = $1 AND status = $10
		RETURNING %s
	`, certificateColumns)

	var updated certificatemodel.Certificate
	err := scanCertificate(
		r.querier(ctx).QueryRow(
			ctx,
			query,
			id,
			string(params.Status),
			string(params.Source),
			params.VerifiedBy,
			params.VerifiedAt,
			params.RejectedReason,
			params.RejectedBy,
			params.RejectedAt,
			params.UpdatedAt,
			string(certificatemodel.StatusSelfDeclared),
		),
		&updated,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%s: %w", op, certificatemodel.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: query row: %w", op, err)
	}

	return &updated, nil
}

// RevokeCertificate moves a verified certificate to revoked. The status guard in WHERE keeps
// the transition atomic: revoking an already revoked/expired certificate affects no rows.
func (r *Repository) RevokeCertificate(ctx context.Context, id uuid.UUID, revokedBy uuid.UUID, reason string, revokedAt time.Time) (*certificatemodel.Certificate, error) {
	const op = "repository.postgres.RevokeCertificate"

	query := fmt.Sprintf(`
		UPDATE certificates
		SET status = $2,
		    revoked_reason = $3,
		    revoked_by = $4,
		    revoked_at = $5,
		    updated_at = $5
		WHERE id = $1 AND status = $6
		RETURNING %s
	`, certificateColumns)

	var updated certificatemodel.Certificate
	err := scanCertificate(
		r.querier(ctx).QueryRow(
			ctx,
			query,
			id,
			string(certificatemodel.StatusRevoked),
			reason,
			revokedBy,
			revokedAt,
			string(certificatemodel.StatusVerified),
		),
		&updated,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%s: %w", op, certificatemodel.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: query row: %w", op, err)
	}

	return &updated, nil
}

func (r *Repository) DeleteCertificate(ctx context.Context, id uuid.UUID) error {
	const op = "repository.postgres.DeleteCertificate"

	const query = `
		DELETE FROM certificates
		WHERE id = $1
	`

	tag, err := r.querier(ctx).Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("%s: exec: %w", op, err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%s: %w", op, certificatemodel.ErrCertificateNotFound)
	}

	return nil
}
