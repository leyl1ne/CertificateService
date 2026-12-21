package certificatetype

import (
	"context"

	"github.com/google/uuid"
	certificatetypemodel "github.com/leyl1ne/CertificateService/internal/model/certificatetype"
)

//go:generate go run github.com/vektra/mockery/v2@latest --name=Repository
type Repository interface {
	CreateCertificateType(ctx context.Context, ct certificatetypemodel.CertificateType) (*certificatetypemodel.CertificateType, error)
	GetCertificateTypeByCode(ctx context.Context, code string) (*certificatetypemodel.CertificateType, error)
	ListCertificateTypes(ctx context.Context) ([]certificatetypemodel.CertificateType, error)
}

type CreateCertificateTypeInput struct {
	Code        string
	Name        string
	Description *string
}

type CertificateTypeOutput struct {
	ID          uuid.UUID
	Code        string
	Name        string
	Description *string
	IsActive    bool
}

func toCertificateTypeOutput(ct *certificatetypemodel.CertificateType) *CertificateTypeOutput {
	return &CertificateTypeOutput{
		ID:          ct.ID,
		Code:        ct.Code,
		Name:        ct.Name,
		Description: ct.Description,
		IsActive:    ct.IsActive,
	}
}

func toCertificateTypeListOutput(types []certificatetypemodel.CertificateType) []CertificateTypeOutput {
	result := make([]CertificateTypeOutput, 0, len(types))
	for i := range types {
		result = append(result, *toCertificateTypeOutput(&types[i]))
	}
	return result
}
