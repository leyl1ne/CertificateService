package certificate

import (
	"time"

	"github.com/google/uuid"
)

type ProductLink struct {
	ID            uuid.UUID
	CertificateID uuid.UUID
	ProductID     *uuid.UUID
	CategoryID    *uuid.UUID
	CreatedAt     time.Time
}

func NewProductLink(certificateID uuid.UUID, productID, categoryID *uuid.UUID) (*ProductLink, error) {
	if certificateID == uuid.Nil {
		return nil, ErrCertificateNotFound
	}

	hasProduct := productID != nil && *productID != uuid.Nil
	hasCategory := categoryID != nil && *categoryID != uuid.Nil
	if !hasProduct && !hasCategory {
		return nil, ErrLinkTargetRequired
	}

	var pID *uuid.UUID
	if hasProduct {
		id := *productID
		pID = &id
	}

	var cID *uuid.UUID
	if hasCategory {
		id := *categoryID
		cID = &id
	}

	return &ProductLink{
		ID:            uuid.New(),
		CertificateID: certificateID,
		ProductID:     pID,
		CategoryID:    cID,
		CreatedAt:     time.Now().UTC(),
	}, nil
}
