package certificate

import (
	"time"

	"github.com/google/uuid"
	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
	certificateservice "github.com/leyl1ne/CertificateService/internal/service/certificate"
)

type UploadCertificateRequest struct {
	CertificateType   string  `json:"certificate_type"   binding:"required,oneof=quality safety organic veterinary"`
	CertificateNumber string  `json:"certificate_number" binding:"required,min=1,max=100"`
	IssuedBy          string  `json:"issued_by"          binding:"required,min=1,max=255"`
	IssuedAt          string  `json:"issued_at"          binding:"required,datetime=2006-01-02"`
	ExpiresAt         string  `json:"expires_at"         binding:"required,datetime=2006-01-02"`
	FileURL           string  `json:"file_url"           binding:"required,min=1"`
	FileHash          *string `json:"file_hash"          binding:"omitempty"`
}

type UpdateCertificateRequest struct {
	CertificateNumber *string `json:"certificate_number" binding:"omitempty,min=1,max=100"`
	IssuedBy          *string `json:"issued_by"          binding:"omitempty,min=1,max=255"`
	IssuedAt          *string `json:"issued_at"          binding:"omitempty,datetime=2006-01-02"`
	ExpiresAt         *string `json:"expires_at"         binding:"omitempty,datetime=2006-01-02"`
	FileURL           *string `json:"file_url"           binding:"omitempty,min=1"`
	FileHash          *string `json:"file_hash"          binding:"omitempty"`
}

type ListCertificatesQuery struct {
	Status         *string `form:"status"          binding:"omitempty,oneof=self_declared verified rejected expired revoked"`
	Type           *string `form:"type"            binding:"omitempty,oneof=quality safety organic veterinary"`
	ExpiringInDays *int    `form:"expiring_in_days" binding:"omitempty,min=1,max=365"`
	Page           int     `form:"page"            binding:"omitempty,min=1"`
	Limit          int     `form:"limit"           binding:"omitempty,min=1,max=100"`
}

type ListExpiringQuery struct {
	Days int `form:"days" binding:"omitempty,min=1,max=365"`
}

type LinkProductRequest struct {
	ProductID  *string `json:"product_id"  binding:"omitempty,uuid"`
	CategoryID *string `json:"category_id" binding:"omitempty,uuid"`
}

type VerifyCertificateRequest struct {
	Method  string  `json:"method"  binding:"required,oneof=manual registry_lookup"`
	Result  string  `json:"result"  binding:"omitempty,oneof=verified rejected"`
	Details *string `json:"details" binding:"omitempty"`
}

type RevokeCertificateRequest struct {
	Reason string `json:"reason" binding:"required,min=1,max=1000"`
}

type CertificateResponse struct {
	ID                uuid.UUID  `json:"id"`
	CompanyID         uuid.UUID  `json:"company_id"`
	CertificateType   string     `json:"certificate_type"`
	CertificateNumber string     `json:"certificate_number"`
	IssuedBy          string     `json:"issued_by"`
	IssuedAt          string     `json:"issued_at"`
	ExpiresAt         string     `json:"expires_at"`
	Status            string     `json:"status"`
	Source            string     `json:"source"`
	FileURL           string     `json:"file_url"`
	FileHash          *string    `json:"file_hash,omitempty"`
	VerifiedBy        *uuid.UUID `json:"verified_by,omitempty"`
	VerifiedAt        *string    `json:"verified_at,omitempty"`
	RejectedReason    *string    `json:"rejected_reason,omitempty"`
	RevokedReason     *string    `json:"revoked_reason,omitempty"`
	UploadedBy        uuid.UUID  `json:"uploaded_by"`
	CreatedAt         string     `json:"created_at"`
	UpdatedAt         *string    `json:"updated_at,omitempty"`
}

type CertificateDetailResponse struct {
	CertificateResponse
	Products      []CertificateProductLinkResponse `json:"products"`
	Verifications []VerificationEntryResponse      `json:"verifications"`
}

type CertificateListResponse struct {
	Certificates []CertificateResponse `json:"certificates"`
	Total        int                   `json:"total"`
	Page         int                   `json:"page"`
	Limit        int                   `json:"limit"`
}

type CertificateProductLinkResponse struct {
	ID            uuid.UUID  `json:"id"`
	CertificateID uuid.UUID  `json:"certificate_id"`
	ProductID     *uuid.UUID `json:"product_id,omitempty"`
	CategoryID    *uuid.UUID `json:"category_id,omitempty"`
	CreatedAt     string     `json:"created_at"`
}

type VerificationEntryResponse struct {
	ID                 uuid.UUID  `json:"id"`
	VerificationMethod string     `json:"verification_method"`
	VerifiedBy         *uuid.UUID `json:"verified_by,omitempty"`
	Result             string     `json:"result"`
	Details            *string    `json:"details,omitempty"`
	At                 string     `json:"at"`
}

func (r *UploadCertificateRequest) ToInput() (certificateservice.UploadCertificateInput, error) {
	issuedAt, err := time.Parse("2006-01-02", r.IssuedAt)
	if err != nil {
		return certificateservice.UploadCertificateInput{}, err
	}

	expiresAt, err := time.Parse("2006-01-02", r.ExpiresAt)
	if err != nil {
		return certificateservice.UploadCertificateInput{}, err
	}

	return certificateservice.UploadCertificateInput{
		CertificateType:   r.CertificateType,
		CertificateNumber: r.CertificateNumber,
		IssuedBy:          r.IssuedBy,
		IssuedAt:          issuedAt,
		ExpiresAt:         expiresAt,
		FileURL:           r.FileURL,
		FileHash:          r.FileHash,
	}, nil
}

func (r *UpdateCertificateRequest) ToInput() (certificateservice.UpdateCertificateInput, error) {
	var issuedAt *time.Time
	if r.IssuedAt != nil && *r.IssuedAt != "" {
		parsed, err := time.Parse("2006-01-02", *r.IssuedAt)
		if err != nil {
			return certificateservice.UpdateCertificateInput{}, err
		}
		issuedAt = &parsed
	}

	var expiresAt *time.Time
	if r.ExpiresAt != nil && *r.ExpiresAt != "" {
		parsed, err := time.Parse("2006-01-02", *r.ExpiresAt)
		if err != nil {
			return certificateservice.UpdateCertificateInput{}, err
		}
		expiresAt = &parsed
	}

	return certificateservice.UpdateCertificateInput{
		CertificateNumber: r.CertificateNumber,
		IssuedBy:          r.IssuedBy,
		IssuedAt:          issuedAt,
		ExpiresAt:         expiresAt,
		FileURL:           r.FileURL,
		FileHash:          r.FileHash,
	}, nil
}

func (q *ListCertificatesQuery) ToFilter() certificateservice.CertificateFilter {
	var status *certificatemodel.Status
	if q.Status != nil && *q.Status != "" {
		s := certificatemodel.Status(*q.Status)
		status = &s
	}

	return certificateservice.CertificateFilter{
		Status:          status,
		CertificateType: q.Type,
		ExpiringInDays:  q.ExpiringInDays,
	}
}

func (r *LinkProductRequest) ToInput() (certificateservice.LinkProductInput, error) {
	var productID *uuid.UUID
	if r.ProductID != nil && *r.ProductID != "" {
		parsed, err := uuid.Parse(*r.ProductID)
		if err != nil {
			return certificateservice.LinkProductInput{}, err
		}
		productID = &parsed
	}

	var categoryID *uuid.UUID
	if r.CategoryID != nil && *r.CategoryID != "" {
		parsed, err := uuid.Parse(*r.CategoryID)
		if err != nil {
			return certificateservice.LinkProductInput{}, err
		}
		categoryID = &parsed
	}

	return certificateservice.LinkProductInput{
		ProductID:  productID,
		CategoryID: categoryID,
	}, nil
}

func (r *VerifyCertificateRequest) ToInput() certificateservice.VerifyCertificateInput {
	return certificateservice.VerifyCertificateInput{
		Method:  certificatemodel.VerificationMethod(r.Method),
		Result:  certificatemodel.VerificationResult(r.Result),
		Details: r.Details,
	}
}

func toCertificateResponse(c *certificateservice.CertificateOutput) CertificateResponse {
	resp := CertificateResponse{
		ID:                c.ID,
		CompanyID:         c.CompanyID,
		CertificateType:   c.CertificateType,
		CertificateNumber: c.CertificateNumber,
		IssuedBy:          c.IssuedBy,
		IssuedAt:          c.IssuedAt.UTC().Format("2006-01-02"),
		ExpiresAt:         c.ExpiresAt.UTC().Format("2006-01-02"),
		Status:            string(c.Status),
		Source:            string(c.Source),
		FileURL:           c.FileURL,
		FileHash:          c.FileHash,
		VerifiedBy:        c.VerifiedBy,
		RejectedReason:    c.RejectedReason,
		RevokedReason:     c.RevokedReason,
		UploadedBy:        c.UploadedBy,
		CreatedAt:         c.CreatedAt.UTC().Format(time.RFC3339),
	}

	if c.VerifiedAt != nil {
		s := c.VerifiedAt.UTC().Format(time.RFC3339)
		resp.VerifiedAt = &s
	}

	if !c.UpdatedAt.IsZero() {
		s := c.UpdatedAt.UTC().Format(time.RFC3339)
		resp.UpdatedAt = &s
	}

	return resp
}

func toCertificateDetailResponse(d *certificateservice.CertificateDetailOutput) CertificateDetailResponse {
	products := make([]CertificateProductLinkResponse, 0, len(d.Products))
	for i := range d.Products {
		products = append(products, toProductLinkResponse(&d.Products[i]))
	}

	verifications := make([]VerificationEntryResponse, 0, len(d.Verifications))
	for i := range d.Verifications {
		verifications = append(verifications, toVerificationEntryResponse(&d.Verifications[i]))
	}

	return CertificateDetailResponse{
		CertificateResponse: toCertificateResponse(&d.CertificateOutput),
		Products:            products,
		Verifications:       verifications,
	}
}

func toCertificateListResponse(list *certificateservice.CertificateListOutput, page, limit int) CertificateListResponse {
	certs := make([]CertificateResponse, 0, len(list.Certificates))
	for i := range list.Certificates {
		certs = append(certs, toCertificateResponse(&list.Certificates[i]))
	}

	return CertificateListResponse{
		Certificates: certs,
		Total:        list.Total,
		Page:         page,
		Limit:        limit,
	}
}

func toProductLinkResponse(l *certificateservice.ProductLinkOutput) CertificateProductLinkResponse {
	return CertificateProductLinkResponse{
		ID:            l.ID,
		CertificateID: l.CertificateID,
		ProductID:     l.ProductID,
		CategoryID:    l.CategoryID,
		CreatedAt:     l.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func toVerificationEntryResponse(v *certificateservice.VerificationEntryOutput) VerificationEntryResponse {
	return VerificationEntryResponse{
		ID:                 v.ID,
		VerificationMethod: string(v.Method),
		VerifiedBy:         v.VerifiedBy,
		Result:             string(v.Result),
		Details:            v.Details,
		At:                 v.At.UTC().Format(time.RFC3339),
	}
}
