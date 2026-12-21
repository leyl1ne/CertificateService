package certificate

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/leyl1ne/CertificateService/internal/infra/registry"
	"github.com/leyl1ne/CertificateService/internal/model/auth"
	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
	certificatetypemodel "github.com/leyl1ne/CertificateService/internal/model/certificatetype"
	"github.com/leyl1ne/CertificateService/internal/service"
)

type Service struct {
	repo           Repository
	registryClient registry.Client
}

func NewService(repo Repository, registryClient registry.Client) *Service {
	if registryClient == nil {
		registryClient = registry.NewStubClient()
	}

	return &Service{
		repo:           repo,
		registryClient: registryClient,
	}
}

func (s *Service) UploadCertificate(ctx context.Context, input UploadCertificateInput) (*CertificateOutput, error) {
	const op = "service.certificate.UploadCertificate"

	user, ok := auth.UserFromContext(ctx)
	if !ok || !auth.CanUploadCertificate(user) || user.CompanyID == uuid.Nil {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// Respect certificate_types directory if an entry exists and is inactive.
	ct, err := s.repo.GetCertificateTypeByCode(ctxTimeout, strings.TrimSpace(input.CertificateType))
	if err != nil && !errors.Is(err, certificatetypemodel.ErrTypeNotFound) {
		return nil, fmt.Errorf("%s: check certificate type: %w", op, err)
	}
	if ct != nil && !ct.IsActive {
		return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateTypeInactive)
	}

	cert, err := certificatemodel.NewCertificate(
		user.CompanyID,
		input.CertificateType,
		input.CertificateNumber,
		input.IssuedBy,
		input.IssuedAt,
		input.ExpiresAt,
		input.FileURL,
		input.FileHash,
		user.ID,
	)
	if err != nil {
		return nil, mapCertificateValidationError(op, err)
	}

	created, err := s.repo.CreateCertificate(ctxTimeout, *cert)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrInvalidDateRange) {
			return nil, mapCertificateValidationError(op, err)
		}
		return nil, fmt.Errorf("%s: create certificate: %w", op, err)
	}

	// TODO(phase-2-events): write certificate.uploaded event to outbox table.

	return toCertificateOutput(created), nil
}

func (s *Service) GetCertificateByID(ctx context.Context, id uuid.UUID) (*CertificateOutput, error) {
	const op = "service.certificate.GetCertificateByID"

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cert, err := s.repo.GetCertificateByID(ctxTimeout, id)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: get certificate by id: %w", op, err)
	}

	return toCertificateOutput(cert), nil
}

func (s *Service) GetCertificateDetail(ctx context.Context, id uuid.UUID) (*CertificateDetailOutput, error) {
	const op = "service.certificate.GetCertificateDetail"

	user, ok := auth.UserFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cert, err := s.repo.GetCertificateByID(ctxTimeout, id)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: get certificate by id: %w", op, err)
	}

	if !auth.CanViewCompanyResource(user, cert.CompanyID) {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	links, err := s.repo.ListProductLinksByCertificate(ctxTimeout, id)
	if err != nil {
		return nil, fmt.Errorf("%s: list product links: %w", op, err)
	}

	verifications, err := s.repo.ListVerificationsByCertificate(ctxTimeout, id)
	if err != nil {
		return nil, fmt.Errorf("%s: list verifications: %w", op, err)
	}

	products := make([]ProductLinkOutput, 0, len(links))
	for i := range links {
		products = append(products, *toProductLinkOutput(&links[i]))
	}

	verifOutputs := make([]VerificationEntryOutput, 0, len(verifications))
	for i := range verifications {
		verifOutputs = append(verifOutputs, *toVerificationEntryOutput(&verifications[i]))
	}

	return &CertificateDetailOutput{
		CertificateOutput: *toCertificateOutput(cert),
		Products:          products,
		Verifications:     verifOutputs,
	}, nil
}

func (s *Service) ListCertificates(ctx context.Context, filter CertificateFilter, page, limit int) (*CertificateListOutput, error) {
	const op = "service.certificate.ListCertificates"

	user, ok := auth.UserFromContext(ctx)
	if !ok || !auth.CanListCertificates(user) {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	// SELLER sees only their company's certificates; ADMIN sees all.
	if user.Role != auth.RoleAdmin {
		if user.CompanyID == uuid.Nil {
			return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
		}
		companyID := user.CompanyID
		filter.CompanyID = &companyID
	}

	if filter.Status != nil && !certificatemodel.IsValidStatus(*filter.Status) {
		return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"status": "invalid status"}})
	}

	if filter.CertificateType != nil && !certificatetypemodel.IsValidCode(certificatetypemodel.Code(*filter.CertificateType)) {
		return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"type": "invalid certificate type"}})
	}

	if filter.ExpiringInDays != nil && (*filter.ExpiringInDays < 1 || *filter.ExpiringInDays > 365) {
		return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"expiring_in_days": "must be between 1 and 365"}})
	}

	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	result, err := s.repo.ListCertificates(ctxTimeout, filter, page, limit)
	if err != nil {
		return nil, fmt.Errorf("%s: list certificates: %w", op, err)
	}

	outputs := make([]CertificateOutput, 0, len(result.Certificates))
	for i := range result.Certificates {
		outputs = append(outputs, *toCertificateOutput(&result.Certificates[i]))
	}

	return &CertificateListOutput{
		Certificates: outputs,
		Total:        result.Total,
	}, nil
}

func (s *Service) ListExpiringCertificates(ctx context.Context, days int) (*CertificateListOutput, error) {
	const op = "service.certificate.ListExpiringCertificates"

	user, ok := auth.UserFromContext(ctx)
	if !ok || !auth.CanListExpiringCertificates(user) {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	if days == 0 {
		days = 30
	}
	if days < 1 || days > 365 {
		return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"days": "must be between 1 and 365"}})
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	certs, err := s.repo.ListExpiringCertificates(ctxTimeout, days)
	if err != nil {
		return nil, fmt.Errorf("%s: list expiring certificates: %w", op, err)
	}

	outputs := make([]CertificateOutput, 0, len(certs))
	for i := range certs {
		outputs = append(outputs, *toCertificateOutput(&certs[i]))
	}

	return &CertificateListOutput{
		Certificates: outputs,
		Total:        len(outputs),
	}, nil
}

func (s *Service) UpdateCertificate(ctx context.Context, id uuid.UUID, input UpdateCertificateInput) (*CertificateOutput, error) {
	const op = "service.certificate.UpdateCertificate"

	user, ok := auth.UserFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	if input.CertificateNumber == nil &&
		input.IssuedBy == nil &&
		input.IssuedAt == nil &&
		input.ExpiresAt == nil &&
		input.FileURL == nil &&
		input.FileHash == nil {
		return nil, fmt.Errorf("%s: %w", op, service.ErrNothingToUpdate)
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	existing, err := s.repo.GetCertificateByID(ctxTimeout, id)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: get certificate by id: %w", op, err)
	}

	if !auth.CanManageCompanyResource(user, existing.CompanyID) {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	if !existing.CanUpdateMetadata() {
		return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateCannotBeModified)
	}

	params := UpdateCertificateParams{}

	if input.CertificateNumber != nil {
		v := strings.TrimSpace(*input.CertificateNumber)
		if v == "" {
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"certificate_number": "field is required"}})
		}
		if len(v) > 100 {
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"certificate_number": "too long"}})
		}
		params.CertificateNumber = &v
	}

	if input.IssuedBy != nil {
		v := strings.TrimSpace(*input.IssuedBy)
		if v == "" {
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"issued_by": "field is required"}})
		}
		if len(v) > 255 {
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"issued_by": "too long"}})
		}
		params.IssuedBy = &v
	}

	if input.FileURL != nil {
		v := strings.TrimSpace(*input.FileURL)
		if v == "" {
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"file_url": "field is required"}})
		}
		params.FileURL = &v
	}

	if input.FileHash != nil {
		v := strings.TrimSpace(*input.FileHash)
		params.FileHash = &v
	}

	effectiveIssuedAt := existing.IssuedAt
	if input.IssuedAt != nil {
		norm := certificatemodel.NormalizeDate(*input.IssuedAt)
		effectiveIssuedAt = norm
		params.IssuedAt = &norm
	}

	effectiveExpiresAt := existing.ExpiresAt
	if input.ExpiresAt != nil {
		norm := certificatemodel.NormalizeDate(*input.ExpiresAt)
		effectiveExpiresAt = norm
		params.ExpiresAt = &norm
	}

	if !effectiveExpiresAt.After(effectiveIssuedAt) {
		return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"expires_at": "must be after issued_at"}})
	}

	updated, err := s.repo.UpdateCertificateMetadata(ctxTimeout, id, params)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			// The status-guarded UPDATE affected no rows: the certificate was deleted
			// or its status changed between the read above and the write.
			return nil, fmt.Errorf("%s: %w", op, s.resolveConcurrentChange(ctxTimeout, id, service.ErrCertificateCannotBeModified))
		}
		if errors.Is(err, certificatemodel.ErrInvalidDateRange) {
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"expires_at": "must be after issued_at"}})
		}
		return nil, fmt.Errorf("%s: update certificate: %w", op, err)
	}

	return toCertificateOutput(updated), nil
}

func (s *Service) DeleteCertificate(ctx context.Context, id uuid.UUID) error {
	const op = "service.certificate.DeleteCertificate"

	user, ok := auth.UserFromContext(ctx)
	if !ok {
		return fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	existing, err := s.repo.GetCertificateByID(ctxTimeout, id)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return fmt.Errorf("%s: %w", op, service.ErrCertificateNotFound)
		}
		return fmt.Errorf("%s: get certificate by id: %w", op, err)
	}

	if !auth.CanManageCompanyResource(user, existing.CompanyID) {
		return fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	if !existing.CanDelete() {
		return fmt.Errorf("%s: %w", op, service.ErrCertificateCannotBeDeleted)
	}

	if err := s.repo.DeleteCertificate(ctxTimeout, id); err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return fmt.Errorf("%s: %w", op, service.ErrCertificateNotFound)
		}
		return fmt.Errorf("%s: delete certificate: %w", op, err)
	}

	return nil
}

func (s *Service) LinkCertificateToProduct(ctx context.Context, certificateID uuid.UUID, input LinkProductInput) (*ProductLinkOutput, error) {
	const op = "service.certificate.LinkCertificateToProduct"

	user, ok := auth.UserFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	link, err := certificatemodel.NewProductLink(certificateID, input.ProductID, input.CategoryID)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrLinkTargetRequired) {
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{
				"product_id":  "at least one of product_id or category_id must be provided",
				"category_id": "at least one of product_id or category_id must be provided",
			}})
		}
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: build product link: %w", op, err)
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	existing, err := s.repo.GetCertificateByID(ctxTimeout, certificateID)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: get certificate by id: %w", op, err)
	}

	// TODO: verify that input.ProductID belongs to user.CompanyID via ProductService gRPC when available.
	if !auth.CanManageCompanyResource(user, existing.CompanyID) {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	exists, err := s.repo.ProductLinkExists(ctxTimeout, certificateID, link.ProductID, link.CategoryID)
	if err != nil {
		return nil, fmt.Errorf("%s: check product link exists: %w", op, err)
	}
	if exists {
		return nil, fmt.Errorf("%s: %w", op, service.ErrLinkAlreadyExists)
	}

	created, err := s.repo.CreateProductLink(ctxTimeout, *link)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrLinkAlreadyExists) {
			return nil, fmt.Errorf("%s: %w", op, service.ErrLinkAlreadyExists)
		}
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: create product link: %w", op, err)
	}

	return toProductLinkOutput(created), nil
}

func (s *Service) VerifyCertificate(ctx context.Context, id uuid.UUID, input VerifyCertificateInput) (*CertificateOutput, error) {
	const op = "service.certificate.VerifyCertificate"

	user, ok := auth.UserFromContext(ctx)
	if !ok || !auth.CanVerifyCertificate(user) {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	if !certificatemodel.IsValidVerificationMethod(input.Method) {
		return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"method": "must be manual or registry_lookup"}})
	}

	if input.Method == certificatemodel.VerificationMethodManual {
		if input.Result == "" {
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"result": "field is required for manual verification"}})
		}
		if input.Result != certificatemodel.VerificationResultVerified && input.Result != certificatemodel.VerificationResultRejected {
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"result": "must be verified or rejected"}})
		}
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	existing, err := s.repo.GetCertificateByID(ctxTimeout, id)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: get certificate by id: %w", op, err)
	}

	if !existing.CanVerify() {
		return nil, fmt.Errorf("%s: %w", op, service.ErrInvalidStatusTransition)
	}

	details := normalizeOptionalString(input.Details)
	now := time.Now().UTC()

	switch input.Method {
	case certificatemodel.VerificationMethodManual:
		var updated *certificatemodel.Certificate
		err = s.repo.WithTransaction(ctxTimeout, func(txCtx context.Context) error {
			if err := existing.ApplyManualVerification(input.Result, user.ID, details, now); err != nil {
				return err
			}

			updated, err = s.repo.UpdateCertificateVerification(txCtx, id, UpdateVerificationParams{
				Status:         existing.Status,
				Source:         existing.Source,
				VerifiedBy:     existing.VerifiedBy,
				VerifiedAt:     existing.VerifiedAt,
				RejectedReason: existing.RejectedReason,
				RejectedBy:     existing.RejectedBy,
				RejectedAt:     existing.RejectedAt,
				UpdatedAt:      existing.UpdatedAt,
			})
			if err != nil {
				return err
			}

			verifiedBy := user.ID
			_, err = s.repo.CreateVerification(txCtx, certificatemodel.Verification{
				ID:            uuid.New(),
				CertificateID: id,
				Method:        certificatemodel.VerificationMethodManual,
				VerifiedBy:    &verifiedBy,
				Result:        input.Result,
				Details:       details,
				At:            now,
			})
			return err
		})
		if err != nil {
			if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
				return nil, fmt.Errorf("%s: %w", op, s.resolveConcurrentChange(ctxTimeout, id, service.ErrInvalidStatusTransition))
			}
			if errors.Is(err, certificatemodel.ErrInvalidStatusTransition) {
				return nil, fmt.Errorf("%s: %w", op, service.ErrInvalidStatusTransition)
			}
			return nil, fmt.Errorf("%s: manual verify: %w", op, err)
		}

		// TODO(phase-2-events): write certificate.verified or certificate.rejected to outbox table.

		return toCertificateOutput(updated), nil

	case certificatemodel.VerificationMethodRegistryLookup:
		start := time.Now()
		regResp, regErr := s.registryClient.Verify(ctxTimeout, existing.CertificateNumber)
		latencyMs := int(time.Since(start).Milliseconds())

		if regErr != nil {
			errMsg := regErr.Error()
			_ = s.repo.WithTransaction(ctxTimeout, func(txCtx context.Context) error {
				_, err := s.repo.CreateVerification(txCtx, certificatemodel.Verification{
					ID:            uuid.New(),
					CertificateID: id,
					Method:        certificatemodel.VerificationMethodRegistryLookup,
					VerifiedBy:    nil,
					Result:        certificatemodel.VerificationResultError,
					Details:       &errMsg,
					LatencyMs:     &latencyMs,
					At:            now,
				})
				return err
			})
			return nil, fmt.Errorf("%s: %w: %v", op, service.ErrRegistryLookupFailed, regErr)
		}

		verifResult := certificatemodel.VerificationResultRejected
		if regResp.Verified {
			verifResult = certificatemodel.VerificationResultVerified
		}

		resolvedDetails := details
		if resolvedDetails == nil && regResp.Details != "" {
			d := regResp.Details
			resolvedDetails = &d
		}

		var updated *certificatemodel.Certificate
		err = s.repo.WithTransaction(ctxTimeout, func(txCtx context.Context) error {
			if err := existing.ApplyRegistryVerification(certificatemodel.RegistryLookupOutcome{
				Result:       verifResult,
				Details:      resolvedDetails,
				RegistryResp: regResp.RawResponse,
			}, now); err != nil {
				return err
			}

			updated, err = s.repo.UpdateCertificateVerification(txCtx, id, UpdateVerificationParams{
				Status:         existing.Status,
				Source:         existing.Source,
				VerifiedBy:     existing.VerifiedBy,
				VerifiedAt:     existing.VerifiedAt,
				RejectedReason: existing.RejectedReason,
				RejectedBy:     existing.RejectedBy,
				RejectedAt:     existing.RejectedAt,
				UpdatedAt:      existing.UpdatedAt,
			})
			if err != nil {
				return err
			}

			_, err = s.repo.CreateVerification(txCtx, certificatemodel.Verification{
				ID:               uuid.New(),
				CertificateID:    id,
				Method:           certificatemodel.VerificationMethodRegistryLookup,
				VerifiedBy:       nil,
				Result:           verifResult,
				Details:          resolvedDetails,
				RegistryResponse: regResp.RawResponse,
				LatencyMs:        &latencyMs,
				At:               now,
			})
			return err
		})
		if err != nil {
			if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
				return nil, fmt.Errorf("%s: %w", op, s.resolveConcurrentChange(ctxTimeout, id, service.ErrInvalidStatusTransition))
			}
			if errors.Is(err, certificatemodel.ErrInvalidStatusTransition) {
				return nil, fmt.Errorf("%s: %w", op, service.ErrInvalidStatusTransition)
			}
			return nil, fmt.Errorf("%s: registry verify: %w", op, err)
		}

		// TODO(phase-2-events): write certificate.verified or certificate.rejected to outbox table.

		return toCertificateOutput(updated), nil

	default:
		return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"method": "invalid verification method"}})
	}
}

func (s *Service) RevokeCertificate(ctx context.Context, id uuid.UUID, reason string) (*CertificateOutput, error) {
	const op = "service.certificate.RevokeCertificate"

	user, ok := auth.UserFromContext(ctx)
	if !ok || !auth.CanRevokeCertificate(user) {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"reason": "field is required"}})
	}
	if len(reason) > 1000 {
		return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"reason": "too long"}})
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	existing, err := s.repo.GetCertificateByID(ctxTimeout, id)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateNotFound)
		}
		return nil, fmt.Errorf("%s: get certificate by id: %w", op, err)
	}

	if !existing.CanRevoke() {
		return nil, fmt.Errorf("%s: %w", op, service.ErrInvalidStatusTransition)
	}

	now := time.Now().UTC()
	revoked, err := s.repo.RevokeCertificate(ctxTimeout, id, user.ID, reason, now)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return nil, fmt.Errorf("%s: %w", op, s.resolveConcurrentChange(ctxTimeout, id, service.ErrInvalidStatusTransition))
		}
		return nil, fmt.Errorf("%s: revoke certificate: %w", op, err)
	}

	// TODO(phase-2-events): write certificate.revoked event to outbox table.

	return toCertificateOutput(revoked), nil
}

// --- gRPC-oriented verification methods ---

func (s *Service) GetProductCertificates(ctx context.Context, productID uuid.UUID) ([]CertificateOutput, error) {
	const op = "service.certificate.GetProductCertificates"

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	grouped, err := s.repo.ListCertificatesByProductIDs(ctxTimeout, []uuid.UUID{productID})
	if err != nil {
		return nil, fmt.Errorf("%s: list certificates by product: %w", op, err)
	}

	certs := grouped[productID]
	outputs := make([]CertificateOutput, 0, len(certs))
	for i := range certs {
		outputs = append(outputs, *toCertificateOutput(&certs[i]))
	}

	return outputs, nil
}

func (s *Service) VerifyProductCertificates(ctx context.Context, productIDs []uuid.UUID) (*ProductCertificatesVerificationOutput, error) {
	const op = "service.certificate.VerifyProductCertificates"

	ctxTimeout, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// This method sits on the OrderService checkout path, so the whole batch
	// is fetched with a single query instead of one query per product.
	grouped, err := s.repo.ListCertificatesByProductIDs(ctxTimeout, productIDs)
	if err != nil {
		return nil, fmt.Errorf("%s: list certificates by product ids: %w", op, err)
	}

	now := time.Now().UTC()
	results := make([]ProductVerificationOutput, 0, len(productIDs))
	allValid := true

	// results[i] always corresponds to productIDs[i], duplicates included.
	for _, productID := range productIDs {
		res := evaluateProductCertificates(productID, grouped[productID], now)
		if !res.HasValidCertificate {
			allValid = false
		}
		results = append(results, res)
	}

	return &ProductCertificatesVerificationOutput{
		AllValid: allValid,
		Results:  results,
	}, nil
}

func (s *Service) VerifySingleCertificate(ctx context.Context, certificateID uuid.UUID) (*SingleCertificateVerificationOutput, error) {
	const op = "service.certificate.VerifySingleCertificate"

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cert, err := s.repo.GetCertificateByID(ctxTimeout, certificateID)
	if err != nil {
		if errors.Is(err, certificatemodel.ErrCertificateNotFound) {
			return &SingleCertificateVerificationOutput{
				Valid:         false,
				CertificateID: certificateID,
				Reason:        "not_found",
			}, nil
		}
		return nil, fmt.Errorf("%s: get certificate by id: %w", op, err)
	}

	now := time.Now().UTC()
	exp := cert.ExpiresAt
	valid := cert.IsValidAt(now)

	return &SingleCertificateVerificationOutput{
		Valid:         valid,
		CertificateID: cert.ID,
		Status:        cert.Status,
		ExpiresAt:     &exp,
		Reason:        cert.InvalidReason(now),
	}, nil
}

func evaluateProductCertificates(productID uuid.UUID, certs []certificatemodel.Certificate, now time.Time) ProductVerificationOutput {
	if len(certs) == 0 {
		return ProductVerificationOutput{
			ProductID:           productID,
			HasValidCertificate: false,
			Reason:              "no_certificate",
		}
	}

	// Pick the valid certificate with the latest expiration date.
	var bestValid *certificatemodel.Certificate
	for i := range certs {
		if certs[i].IsValidAt(now) {
			if bestValid == nil || certs[i].ExpiresAt.After(bestValid.ExpiresAt) {
				bestValid = &certs[i]
			}
		}
	}

	if bestValid != nil {
		certID := bestValid.ID
		exp := bestValid.ExpiresAt
		return ProductVerificationOutput{
			ProductID:           productID,
			HasValidCertificate: true,
			CertificateID:       &certID,
			ExpiresAt:           &exp,
			Reason:              "",
		}
	}

	// No valid certificate — determine the most informative reason.
	hasStatus := make(map[certificatemodel.Status]bool, len(certs))
	for i := range certs {
		hasStatus[certs[i].Status] = true
	}

	reason := "no_certificate"
	switch {
	case hasStatus[certificatemodel.StatusRevoked]:
		reason = "revoked"
	case hasStatus[certificatemodel.StatusExpired]:
		reason = "expired"
	case hasStatus[certificatemodel.StatusVerified]:
		// Verified in DB, but expires_at <= today
		reason = "expired"
	case hasStatus[certificatemodel.StatusRejected]:
		reason = "rejected"
	case hasStatus[certificatemodel.StatusSelfDeclared]:
		reason = "not_verified"
	}

	return ProductVerificationOutput{
		ProductID:           productID,
		HasValidCertificate: false,
		Reason:              reason,
	}
}

// resolveConcurrentChange explains why a status-guarded write affected no rows:
// the certificate no longer exists (ErrCertificateNotFound) or its status was changed
// by a concurrent request (statusChangedErr).
func (s *Service) resolveConcurrentChange(ctx context.Context, id uuid.UUID, statusChangedErr error) error {
	if _, err := s.repo.GetCertificateByID(ctx, id); err != nil {
		return service.ErrCertificateNotFound
	}

	return statusChangedErr
}

func mapCertificateValidationError(op string, err error) error {
	fields := make(map[string]string)

	switch {
	case errors.Is(err, certificatemodel.ErrInvalidCertificateType):
		fields["certificate_type"] = "invalid certificate type"
	case errors.Is(err, certificatemodel.ErrCertificateNumberRequired):
		fields["certificate_number"] = "field is required"
	case errors.Is(err, certificatemodel.ErrCertificateNumberTooLong):
		fields["certificate_number"] = "too long"
	case errors.Is(err, certificatemodel.ErrIssuedByRequired):
		fields["issued_by"] = "field is required"
	case errors.Is(err, certificatemodel.ErrIssuedByTooLong):
		fields["issued_by"] = "too long"
	case errors.Is(err, certificatemodel.ErrIssuedAtRequired):
		fields["issued_at"] = "field is required"
	case errors.Is(err, certificatemodel.ErrExpiresAtRequired):
		fields["expires_at"] = "field is required"
	case errors.Is(err, certificatemodel.ErrInvalidDateRange):
		fields["expires_at"] = "must be after issued_at"
	case errors.Is(err, certificatemodel.ErrFileURLRequired):
		fields["file_url"] = "field is required"
	case errors.Is(err, certificatemodel.ErrCompanyIDIsRequired):
		return fmt.Errorf("%s: %w", op, service.ErrForbidden)
	case errors.Is(err, certificatemodel.ErrUploadedByIsRequired):
		return fmt.Errorf("%s: %w", op, service.ErrForbidden)
	default:
		return fmt.Errorf("%s: validate certificate: %w", op, err)
	}

	return fmt.Errorf("%s: %w", op, service.ValidationError{Fields: fields})
}

func normalizeOptionalString(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
