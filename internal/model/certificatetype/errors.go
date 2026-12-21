package certificatetype

import "errors"

var (
	ErrInvalidCode          = errors.New("invalid certificate type code")
	ErrNameIsRequired       = errors.New("certificate type name is required")
	ErrNameIsTooLong        = errors.New("certificate type name is too long")
	ErrDescriptionIsTooLong = errors.New("certificate type description is too long")
	ErrTypeNotFound         = errors.New("certificate type not found")
	ErrTypeAlreadyExists    = errors.New("certificate type already exists")
	ErrTypeInactive         = errors.New("certificate type is inactive")
)
