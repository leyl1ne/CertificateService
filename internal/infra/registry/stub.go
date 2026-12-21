package registry

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// StubClient is an MVP stub for the external government registry (e.g. Rosselkhoznadzor).
// Per certificate_schema.sql, it responds 'verified' for certificate numbers starting with 'REG-',
// and 'rejected' for all others.
type StubClient struct {
	registryName string
}

func NewStubClient() *StubClient {
	return &StubClient{
		registryName: "external_registry_stub",
	}
}

type stubPayload struct {
	Registry          string `json:"registry"`
	CertificateNumber string `json:"certificate_number"`
	Status            string `json:"status"`
	Details           string `json:"details"`
	CheckedAt         string `json:"checked_at"`
}

func (c *StubClient) Verify(_ context.Context, certificateNumber string) (*Response, error) {
	now := time.Now().UTC()
	trimmed := strings.TrimSpace(certificateNumber)

	verified := strings.HasPrefix(trimmed, "REG-")
	status := "rejected"
	details := "certificate not found in external registry"
	if verified {
		status = "verified"
		details = "verified by external registry stub"
	}

	raw, _ := json.Marshal(stubPayload{
		Registry:          c.registryName,
		CertificateNumber: trimmed,
		Status:            status,
		Details:           details,
		CheckedAt:         now.Format(time.RFC3339),
	})

	return &Response{
		Verified:     verified,
		RegistryName: c.registryName,
		Details:      details,
		RawResponse:  raw,
		CheckedAt:    now,
	}, nil
}
