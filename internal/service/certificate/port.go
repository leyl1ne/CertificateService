package certificate

import (
	"context"
	"time"

	"github.com/google/uuid"
	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
	certificatetypemodel "github.com/leyl1ne/CertificateService/internal/model/certificatetype"
)

//go:generate go run github.com/vektra/mockery/v2@latest --name=Repository
type Repository interface {
	WithTransaction(ctx context.Context, fn func(txCtx context.Context) error) error

	CreateCertificate(ctx context.Context, cert certificatemodel.Certificate) (*certificatemodel.Certificate, error)
	GetCertificateByID(ctx context.Context, id uuid.UUID) (*certificatemodel.Certificate, error)
	ListCertificates(ctx context.Context, filter CertificateFilter, page, limit int) (*CertificateListResult, error)
	ListExpiringCertificates(ctx context.Context, days int) ([]certificatemodel.Certificate, error)
	UpdateCertificateMetadata(ctx context.Context, id uuid.UUID, params UpdateCertificateParams) (*certificatemodel.Certificate, error)
	UpdateCertificateVerification(ctx context.Context, id uuid.UUID, params UpdateVerificationParams) (*certificatemodel.Certificate, error)
	RevokeCertificate(ctx context.Context, id uuid.UUID, revokedBy uuid.UUID, reason string, revokedAt time.Time) (*certificatemodel.Certificate, error)
	DeleteCertificate(ctx context.Context, id uuid.UUID) error

	CreateProductLink(ctx context.Context, link certificatemodel.ProductLink) (*certificatemodel.ProductLink, error)
	ProductLinkExists(ctx context.Context, certificateID uuid.UUID, productID, categoryID *uuid.UUID) (bool, error)
	ListProductLinksByCertificate(ctx context.Context, certificateID uuid.UUID) ([]certificatemodel.ProductLink, error)
	ListCertificatesByProductIDs(ctx context.Context, productIDs []uuid.UUID) (map[uuid.UUID][]certificatemodel.Certificate, error)

	CreateVerification(ctx context.Context, v certificatemodel.Verification) (*certificatemodel.Verification, error)
	ListVerificationsByCertificate(ctx context.Context, certificateID uuid.UUID) ([]certificatemodel.Verification, error)

	GetCertificateTypeByCode(ctx context.Context, code string) (*certificatetypemodel.CertificateType, error)
}

// --- Input types ---

type UploadCertificateInput struct {
	CertificateType   string
	CertificateNumber string
	IssuedBy          string
	IssuedAt          time.Time
	ExpiresAt         time.Time
	FileURL           string
	FileHash          *string
}

type UpdateCertificateInput struct {
	CertificateNumber *string
	IssuedBy          *string
	IssuedAt          *time.Time
	ExpiresAt         *time.Time
	FileURL           *string
	FileHash          *string
}

type LinkProductInput struct {
	ProductID  *uuid.UUID
	CategoryID *uuid.UUID
}

type VerifyCertificateInput struct {
	Method  certificatemodel.VerificationMethod
	Result  certificatemodel.VerificationResult
	Details *string
}

type CertificateFilter struct {
	CompanyID       *uuid.UUID
	Status          *certificatemodel.Status
	CertificateType *string
	ExpiringInDays  *int
}

// --- Repository parameter types ---

type UpdateCertificateParams struct {
	CertificateNumber *string
	IssuedBy          *string
	IssuedAt          *time.Time
	ExpiresAt         *time.Time
	FileURL           *string
	FileHash          *string
}

type UpdateVerificationParams struct {
	Status         certificatemodel.Status
	Source         certificatemodel.Source
	VerifiedBy     *uuid.UUID
	VerifiedAt     *time.Time
	RejectedReason *string
	RejectedBy     *uuid.UUID
	RejectedAt     *time.Time
	UpdatedAt      time.Time
}

type CertificateListResult struct {
	Certificates []certificatemodel.Certificate
	Total        int
}

// --- Output types ---

type CertificateOutput struct {
	ID                uuid.UUID
	CompanyID         uuid.UUID
	CertificateType   string
	CertificateNumber string
	IssuedBy          string
	IssuedAt          time.Time
	ExpiresAt         time.Time
	Status            certificatemodel.Status
	Source            certificatemodel.Source
	FileURL           string
	FileHash          *string
	VerifiedBy        *uuid.UUID
	VerifiedAt        *time.Time
	RejectedReason    *string
	RevokedReason     *string
	UploadedBy        uuid.UUID
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type ProductLinkOutput struct {
	ID            uuid.UUID
	CertificateID uuid.UUID
	ProductID     *uuid.UUID
	CategoryID    *uuid.UUID
	CreatedAt     time.Time
}

type VerificationEntryOutput struct {
	ID         uuid.UUID
	Method     certificatemodel.VerificationMethod
	VerifiedBy *uuid.UUID
	Result     certificatemodel.VerificationResult
	Details    *string
	At         time.Time
}

type CertificateDetailOutput struct {
	CertificateOutput
	Products      []ProductLinkOutput
	Verifications []VerificationEntryOutput
}

type CertificateListOutput struct {
	Certificates []CertificateOutput
	Total        int
}

type ProductVerificationOutput struct {
	ProductID           uuid.UUID
	HasValidCertificate bool
	CertificateID       *uuid.UUID
	ExpiresAt           *time.Time
	Reason              string
}

type ProductCertificatesVerificationOutput struct {
	AllValid bool
	Results  []ProductVerificationOutput
}

type SingleCertificateVerificationOutput struct {
	Valid         bool
	CertificateID uuid.UUID
	Status        certificatemodel.Status
	ExpiresAt     *time.Time
	Reason        string
}

// --- Converters ---

func toCertificateOutput(c *certificatemodel.Certificate) *CertificateOutput {
	return &CertificateOutput{
		ID:                c.ID,
		CompanyID:         c.CompanyID,
		CertificateType:   c.CertificateType,
		CertificateNumber: c.CertificateNumber,
		IssuedBy:          c.IssuedBy,
		IssuedAt:          c.IssuedAt,
		ExpiresAt:         c.ExpiresAt,
		Status:            c.Status,
		Source:            c.Source,
		FileURL:           c.FileURL,
		FileHash:          c.FileHash,
		VerifiedBy:        c.VerifiedBy,
		VerifiedAt:        c.VerifiedAt,
		RejectedReason:    c.RejectedReason,
		RevokedReason:     c.RevokedReason,
		UploadedBy:        c.UploadedBy,
		CreatedAt:         c.CreatedAt,
		UpdatedAt:         c.UpdatedAt,
	}
}

func toProductLinkOutput(l *certificatemodel.ProductLink) *ProductLinkOutput {
	return &ProductLinkOutput{
		ID:            l.ID,
		CertificateID: l.CertificateID,
		ProductID:     l.ProductID,
		CategoryID:    l.CategoryID,
		CreatedAt:     l.CreatedAt,
	}
}

func toVerificationEntryOutput(v *certificatemodel.Verification) *VerificationEntryOutput {
	return &VerificationEntryOutput{
		ID:         v.ID,
		Method:     v.Method,
		VerifiedBy: v.VerifiedBy,
		Result:     v.Result,
		Details:    v.Details,
		At:         v.At,
	}
}
