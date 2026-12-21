package handler

import (
	"time"

	certificatev1 "github.com/leyl1ne/CertificateService/api/proto/certificate/v1"
	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
	certificatetypemodel "github.com/leyl1ne/CertificateService/internal/model/certificatetype"
	certificateservice "github.com/leyl1ne/CertificateService/internal/service/certificate"
)

const dateLayout = "2006-01-02"

func toProtoCertificateType(t string) certificatev1.CertificateType {
	switch certificatetypemodel.Code(t) {
	case certificatetypemodel.CodeQuality:
		return certificatev1.CertificateType_CERTIFICATE_TYPE_QUALITY
	case certificatetypemodel.CodeSafety:
		return certificatev1.CertificateType_CERTIFICATE_TYPE_SAFETY
	case certificatetypemodel.CodeOrganic:
		return certificatev1.CertificateType_CERTIFICATE_TYPE_ORGANIC
	case certificatetypemodel.CodeVeterinary:
		return certificatev1.CertificateType_CERTIFICATE_TYPE_VETERINARY
	default:
		return certificatev1.CertificateType_CERTIFICATE_TYPE_UNSPECIFIED
	}
}

func toProtoCertificateStatus(s certificatemodel.Status) certificatev1.CertificateStatus {
	switch s {
	case certificatemodel.StatusSelfDeclared:
		return certificatev1.CertificateStatus_CERTIFICATE_STATUS_SELF_DECLARED
	case certificatemodel.StatusVerified:
		return certificatev1.CertificateStatus_CERTIFICATE_STATUS_VERIFIED
	case certificatemodel.StatusRejected:
		return certificatev1.CertificateStatus_CERTIFICATE_STATUS_REJECTED
	case certificatemodel.StatusExpired:
		return certificatev1.CertificateStatus_CERTIFICATE_STATUS_EXPIRED
	case certificatemodel.StatusRevoked:
		return certificatev1.CertificateStatus_CERTIFICATE_STATUS_REVOKED
	default:
		return certificatev1.CertificateStatus_CERTIFICATE_STATUS_UNSPECIFIED
	}
}

func toProtoCertificate(c *certificateservice.CertificateOutput) *certificatev1.CertificateResponse {
	resp := &certificatev1.CertificateResponse{
		Id:                c.ID.String(),
		CompanyId:         c.CompanyID.String(),
		Type:              toProtoCertificateType(c.CertificateType),
		CertificateNumber: c.CertificateNumber,
		IssuedBy:          c.IssuedBy,
		IssuedAt:          c.IssuedAt.UTC().Format(dateLayout),
		ExpiresAt:         c.ExpiresAt.UTC().Format(dateLayout),
		Status:            toProtoCertificateStatus(c.Status),
		Source:            string(c.Source),
		FileUrl:           c.FileURL,
		UploadedBy:        c.UploadedBy.String(),
		CreatedAt:         c.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:         c.UpdatedAt.UTC().Format(time.RFC3339),
	}

	// Nullable fields are represented by an empty string in the proto contract.
	if c.FileHash != nil {
		resp.FileHash = *c.FileHash
	}
	if c.VerifiedBy != nil {
		resp.VerifiedBy = c.VerifiedBy.String()
	}
	if c.VerifiedAt != nil {
		resp.VerifiedAt = c.VerifiedAt.UTC().Format(time.RFC3339)
	}
	if c.RejectedReason != nil {
		resp.RejectedReason = *c.RejectedReason
	}
	if c.RevokedReason != nil {
		resp.RevokedReason = *c.RevokedReason
	}

	return resp
}

func toProtoProductVerification(v certificateservice.ProductVerificationOutput) *certificatev1.ProductVerification {
	pv := &certificatev1.ProductVerification{
		ProductId:           v.ProductID.String(),
		HasValidCertificate: v.HasValidCertificate,
		Reason:              v.Reason,
	}

	// Nullable fields are represented by an empty string in the proto contract.
	if v.CertificateID != nil {
		pv.CertificateId = v.CertificateID.String()
	}
	if v.ExpiresAt != nil {
		pv.ExpiresAt = v.ExpiresAt.UTC().Format(dateLayout)
	}

	return pv
}
