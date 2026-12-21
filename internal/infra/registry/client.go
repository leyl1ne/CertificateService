package registry

import (
	"context"
	"time"
)

type Response struct {
	Verified     bool
	RegistryName string
	Details      string
	RawResponse  []byte
	CheckedAt    time.Time
}

type Client interface {
	Verify(ctx context.Context, certificateNumber string) (*Response, error)
}
