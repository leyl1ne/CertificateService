package service

import "errors"

var (
	ErrCertificateNotFound          = errors.New("certificate not found")
	ErrCertificateCannotBeModified  = errors.New("certificate cannot be modified in current status")
	ErrCertificateCannotBeDeleted   = errors.New("certificate cannot be deleted in current status")
	ErrInvalidStatusTransition      = errors.New("invalid certificate status transition")
	ErrInvalidDateRange             = errors.New("expires_at must be after issued_at")
	ErrNothingToUpdate              = errors.New("nothing to update")
	ErrVerificationResultRequired   = errors.New("verification result is required for manual verification")
	ErrLinkTargetRequired           = errors.New("at least one of product_id or category_id must be provided")
	ErrLinkAlreadyExists            = errors.New("certificate product link already exists")
	ErrCertificateTypeNotFound      = errors.New("certificate type not found")
	ErrCertificateTypeAlreadyExists = errors.New("certificate type already exists")
	ErrCertificateTypeInactive      = errors.New("certificate type is inactive")
	ErrRegistryLookupFailed         = errors.New("external registry lookup failed")
	ErrForbidden                    = errors.New("forbidden")
	ErrBadRequest                   = errors.New("bad request")
)

type ValidationError struct {
	Fields map[string]string
}

func (e ValidationError) Error() string {
	return "validation failed"
}
