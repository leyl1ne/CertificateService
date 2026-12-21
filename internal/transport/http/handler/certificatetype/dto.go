package certificatetype

import (
	"github.com/google/uuid"
	certificatetypeservice "github.com/leyl1ne/CertificateService/internal/service/certificatetype"
)

type CreateCertificateTypeRequest struct {
	Code        string  `json:"code"        binding:"required,oneof=quality safety organic veterinary"`
	Name        string  `json:"name"        binding:"required,min=1,max=100"`
	Description *string `json:"description" binding:"omitempty,max=500"`
}

type CertificateTypeResponse struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	IsActive    bool      `json:"is_active"`
}

type CertificateTypeListResponse struct {
	Types []CertificateTypeResponse `json:"types"`
}

func (r *CreateCertificateTypeRequest) ToInput() certificatetypeservice.CreateCertificateTypeInput {
	return certificatetypeservice.CreateCertificateTypeInput{
		Code:        r.Code,
		Name:        r.Name,
		Description: r.Description,
	}
}

func toCertificateTypeResponse(ct *certificatetypeservice.CertificateTypeOutput) CertificateTypeResponse {
	return CertificateTypeResponse{
		ID:          ct.ID,
		Code:        ct.Code,
		Name:        ct.Name,
		Description: ct.Description,
		IsActive:    ct.IsActive,
	}
}

func toCertificateTypeListResponse(list []certificatetypeservice.CertificateTypeOutput) CertificateTypeListResponse {
	types := make([]CertificateTypeResponse, 0, len(list))
	for i := range list {
		types = append(types, toCertificateTypeResponse(&list[i]))
	}

	return CertificateTypeListResponse{
		Types: types,
	}
}
