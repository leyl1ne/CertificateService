package certificatetype

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/leyl1ne/CertificateService/internal/model/auth"
	certificatetypemodel "github.com/leyl1ne/CertificateService/internal/model/certificatetype"
	"github.com/leyl1ne/CertificateService/internal/service"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) ListCertificateTypes(ctx context.Context) ([]CertificateTypeOutput, error) {
	const op = "service.certificatetype.ListCertificateTypes"

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	types, err := s.repo.ListCertificateTypes(ctxTimeout)
	if err != nil {
		return nil, fmt.Errorf("%s: list certificate types: %w", op, err)
	}

	return toCertificateTypeListOutput(types), nil
}

func (s *Service) CreateCertificateType(ctx context.Context, input CreateCertificateTypeInput) (*CertificateTypeOutput, error) {
	const op = "service.certificatetype.CreateCertificateType"

	user, ok := auth.UserFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	if !auth.CanManageCertificateTypes(user) {
		return nil, fmt.Errorf("%s: %w", op, service.ErrForbidden)
	}

	ct, err := certificatetypemodel.NewCertificateType(input.Code, input.Name, input.Description)
	if err != nil {
		switch {
		case errors.Is(err, certificatetypemodel.ErrInvalidCode):
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"code": "invalid certificate type"}})
		case errors.Is(err, certificatetypemodel.ErrNameIsRequired):
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"name": "field is required"}})
		case errors.Is(err, certificatetypemodel.ErrNameIsTooLong):
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"name": "too long"}})
		case errors.Is(err, certificatetypemodel.ErrDescriptionIsTooLong):
			return nil, fmt.Errorf("%s: %w", op, service.ValidationError{Fields: map[string]string{"description": "too long"}})
		default:
			return nil, fmt.Errorf("%s: build certificate type: %w", op, err)
		}
	}

	ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	created, err := s.repo.CreateCertificateType(ctxTimeout, *ct)
	if err != nil {
		if errors.Is(err, certificatetypemodel.ErrTypeAlreadyExists) {
			return nil, fmt.Errorf("%s: %w", op, service.ErrCertificateTypeAlreadyExists)
		}
		return nil, fmt.Errorf("%s: create certificate type: %w", op, err)
	}

	return toCertificateTypeOutput(created), nil
}
