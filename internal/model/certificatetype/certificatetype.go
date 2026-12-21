package certificatetype

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

type Code string

const (
	CodeQuality    Code = "quality"
	CodeSafety     Code = "safety"
	CodeOrganic    Code = "organic"
	CodeVeterinary Code = "veterinary"
)

func IsValidCode(code Code) bool {
	switch code {
	case CodeQuality, CodeSafety, CodeOrganic, CodeVeterinary:
		return true
	default:
		return false
	}
}

type CertificateType struct {
	ID          uuid.UUID
	Code        string
	Name        string
	Description *string
	IsActive    bool
	CreatedAt   time.Time
}

func NewCertificateType(code, name string, description *string) (*CertificateType, error) {
	trimmedCode := strings.TrimSpace(code)
	trimmedName := strings.TrimSpace(name)

	if !IsValidCode(Code(trimmedCode)) {
		return nil, ErrInvalidCode
	}

	switch {
	case trimmedName == "":
		return nil, ErrNameIsRequired
	case len(trimmedName) > 100:
		return nil, ErrNameIsTooLong
	}

	var desc *string
	if description != nil {
		d := strings.TrimSpace(*description)
		if len(d) > 500 {
			return nil, ErrDescriptionIsTooLong
		}
		if d != "" {
			desc = &d
		}
	}

	return &CertificateType{
		ID:          uuid.New(),
		Code:        trimmedCode,
		Name:        trimmedName,
		Description: desc,
		IsActive:    true,
		CreatedAt:   time.Now().UTC(),
	}, nil
}
