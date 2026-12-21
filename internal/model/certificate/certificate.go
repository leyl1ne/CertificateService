package certificate

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	certificatetypemodel "github.com/leyl1ne/CertificateService/internal/model/certificatetype"
)

type Status string

const (
	StatusSelfDeclared Status = "self_declared"
	StatusVerified     Status = "verified"
	StatusRejected     Status = "rejected"
	StatusExpired      Status = "expired"
	StatusRevoked      Status = "revoked"
)

func IsValidStatus(s Status) bool {
	switch s {
	case StatusSelfDeclared, StatusVerified, StatusRejected, StatusExpired, StatusRevoked:
		return true
	default:
		return false
	}
}

type Source string

const (
	SourceSelfDeclared     Source = "self_declared"
	SourceExternalRegistry Source = "external_registry"
)

func IsValidSource(s Source) bool {
	switch s {
	case SourceSelfDeclared, SourceExternalRegistry:
		return true
	default:
		return false
	}
}

type VerificationMethod string

const (
	VerificationMethodManual         VerificationMethod = "manual"
	VerificationMethodRegistryLookup VerificationMethod = "registry_lookup"
)

func IsValidVerificationMethod(m VerificationMethod) bool {
	switch m {
	case VerificationMethodManual, VerificationMethodRegistryLookup:
		return true
	default:
		return false
	}
}

type VerificationResult string

const (
	VerificationResultVerified VerificationResult = "verified"
	VerificationResultRejected VerificationResult = "rejected"
	VerificationResultError    VerificationResult = "error"
)

func IsValidVerificationResult(r VerificationResult) bool {
	switch r {
	case VerificationResultVerified, VerificationResultRejected, VerificationResultError:
		return true
	default:
		return false
	}
}

type Certificate struct {
	ID                uuid.UUID
	CompanyID         uuid.UUID
	CertificateType   string
	CertificateNumber string
	IssuedBy          string
	IssuedAt          time.Time
	ExpiresAt         time.Time

	Status Status
	Source Source

	FileURL  string
	FileHash *string

	VerifiedBy *uuid.UUID
	VerifiedAt *time.Time

	RejectedReason *string
	RejectedBy     *uuid.UUID
	RejectedAt     *time.Time

	RevokedReason *string
	RevokedBy     *uuid.UUID
	RevokedAt     *time.Time

	UploadedBy uuid.UUID

	CreatedAt time.Time
	UpdatedAt time.Time
}

func NormalizeDate(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func NewCertificate(
	companyID uuid.UUID,
	certType string,
	certificateNumber string,
	issuedBy string,
	issuedAt time.Time,
	expiresAt time.Time,
	fileURL string,
	fileHash *string,
	uploadedBy uuid.UUID,
) (*Certificate, error) {
	certType = strings.TrimSpace(certType)
	certificateNumber = strings.TrimSpace(certificateNumber)
	issuedBy = strings.TrimSpace(issuedBy)
	fileURL = strings.TrimSpace(fileURL)

	issuedDate := NormalizeDate(issuedAt)
	expiresDate := NormalizeDate(expiresAt)

	switch {
	case companyID == uuid.Nil:
		return nil, ErrCompanyIDIsRequired
	case !certificatetypemodel.IsValidCode(certificatetypemodel.Code(certType)):
		return nil, ErrInvalidCertificateType
	case certificateNumber == "":
		return nil, ErrCertificateNumberRequired
	case len(certificateNumber) > 100:
		return nil, ErrCertificateNumberTooLong
	case issuedBy == "":
		return nil, ErrIssuedByRequired
	case len(issuedBy) > 255:
		return nil, ErrIssuedByTooLong
	case issuedDate.IsZero():
		return nil, ErrIssuedAtRequired
	case expiresDate.IsZero():
		return nil, ErrExpiresAtRequired
	case !expiresDate.After(issuedDate):
		return nil, ErrInvalidDateRange
	case fileURL == "":
		return nil, ErrFileURLRequired
	case uploadedBy == uuid.Nil:
		return nil, ErrUploadedByIsRequired
	}

	var hash *string
	if fileHash != nil {
		h := strings.TrimSpace(*fileHash)
		if h != "" {
			hash = &h
		}
	}

	now := time.Now().UTC()

	return &Certificate{
		ID:                uuid.New(),
		CompanyID:         companyID,
		CertificateType:   certType,
		CertificateNumber: certificateNumber,
		IssuedBy:          issuedBy,
		IssuedAt:          issuedDate,
		ExpiresAt:         expiresDate,
		Status:            StatusSelfDeclared,
		Source:            SourceSelfDeclared,
		FileURL:           fileURL,
		FileHash:          hash,
		UploadedBy:        uploadedBy,
		CreatedAt:         now,
		UpdatedAt:         now,
	}, nil
}

func (c *Certificate) CanUpdateMetadata() bool {
	return c.Status == StatusSelfDeclared
}

func (c *Certificate) CanDelete() bool {
	return c.Status == StatusSelfDeclared || c.Status == StatusRejected
}

func (c *Certificate) CanVerify() bool {
	return c.Status == StatusSelfDeclared
}

func (c *Certificate) CanRevoke() bool {
	return c.Status == StatusVerified
}

// IsValidAt checks whether the certificate is verified and not expired at the given point in time.
// Matches certificate.proto: status=verified, expires_at > now (date comparison).
func (c *Certificate) IsValidAt(now time.Time) bool {
	if c.Status != StatusVerified {
		return false
	}

	today := NormalizeDate(now)
	exp := NormalizeDate(c.ExpiresAt)
	return exp.After(today)
}

func (c *Certificate) ApplyManualVerification(result VerificationResult, verifiedBy uuid.UUID, details *string, now time.Time) error {
	if !c.CanVerify() {
		return ErrInvalidStatusTransition
	}

	switch result {
	case VerificationResultVerified:
		c.Status = StatusVerified
		c.VerifiedBy = &verifiedBy
		t := now.UTC()
		c.VerifiedAt = &t
		c.UpdatedAt = t
		return nil
	case VerificationResultRejected:
		c.Status = StatusRejected
		c.RejectedBy = &verifiedBy
		t := now.UTC()
		c.RejectedAt = &t
		c.RejectedReason = details
		c.UpdatedAt = t
		return nil
	default:
		return ErrInvalidVerificationResult
	}
}

type RegistryLookupOutcome struct {
	Result       VerificationResult
	Details      *string
	RegistryResp []byte
}

func (c *Certificate) ApplyRegistryVerification(outcome RegistryLookupOutcome, now time.Time) error {
	if !c.CanVerify() {
		return ErrInvalidStatusTransition
	}

	t := now.UTC()
	switch outcome.Result {
	case VerificationResultVerified:
		c.Status = StatusVerified
		c.Source = SourceExternalRegistry
		c.VerifiedBy = nil
		c.VerifiedAt = &t
		c.UpdatedAt = t
		return nil
	case VerificationResultRejected:
		c.Status = StatusRejected
		c.RejectedBy = nil
		c.RejectedAt = &t
		c.RejectedReason = outcome.Details
		c.UpdatedAt = t
		return nil
	case VerificationResultError:
		// Status remains self_declared so verification can be retried.
		c.UpdatedAt = t
		return nil
	default:
		return ErrInvalidVerificationResult
	}
}

func (c *Certificate) Revoke(revokedBy uuid.UUID, reason string, now time.Time) error {
	if !c.CanRevoke() {
		return ErrInvalidStatusTransition
	}

	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrReasonRequired
	}
	if len(reason) > 1000 {
		return ErrReasonTooLong
	}

	t := now.UTC()
	c.Status = StatusRevoked
	c.RevokedBy = &revokedBy
	c.RevokedAt = &t
	c.RevokedReason = &reason
	c.UpdatedAt = t
	return nil
}

func (c *Certificate) InvalidReason(now time.Time) string {
	switch c.Status {
	case StatusSelfDeclared:
		return "not_verified"
	case StatusRejected:
		return "rejected"
	case StatusExpired:
		return "expired"
	case StatusRevoked:
		return "revoked"
	case StatusVerified:
		if !c.IsValidAt(now) {
			return "expired"
		}
		return "valid"
	default:
		return fmt.Sprintf("unknown_status_%s", c.Status)
	}
}
