package certificate

import (
	"time"

	"github.com/google/uuid"
)

type Verification struct {
	ID               uuid.UUID
	CertificateID    uuid.UUID
	Method           VerificationMethod
	VerifiedBy       *uuid.UUID
	Result           VerificationResult
	Details          *string
	RegistryResponse []byte
	LatencyMs        *int
	At               time.Time
}
