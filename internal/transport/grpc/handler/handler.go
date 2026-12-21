package handler

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	certificatev1 "github.com/leyl1ne/CertificateService/api/proto/certificate/v1"
	"github.com/leyl1ne/CertificateService/internal/service"
	certificateservice "github.com/leyl1ne/CertificateService/internal/service/certificate"
	"github.com/leyl1ne/CertificateService/internal/transport/grpc/interceptor"
	"github.com/leyl1ne/CertificateService/pkg/logger"
)

//go:generate go run github.com/vektra/mockery/v2@latest --name=CertificateService
type CertificateService interface {
	GetCertificateByID(ctx context.Context, id uuid.UUID) (*certificateservice.CertificateOutput, error)
	GetProductCertificates(ctx context.Context, productID uuid.UUID) ([]certificateservice.CertificateOutput, error)
	VerifyProductCertificates(ctx context.Context, productIDs []uuid.UUID) (*certificateservice.ProductCertificatesVerificationOutput, error)
	VerifySingleCertificate(ctx context.Context, certificateID uuid.UUID) (*certificateservice.SingleCertificateVerificationOutput, error)
}

// Handler implements certificatev1.CertificateServiceServer. It is called by OrderService
// (checkout), WarehouseService (FBO intake) and AuditService, so it carries no user context:
// authorization stays on the REST/gateway side.
type Handler struct {
	certificatev1.UnimplementedCertificateServiceServer
	log                logger.Logger
	certificateService CertificateService
}

func NewHandler(log logger.Logger, certificateService CertificateService) *Handler {
	return &Handler{
		log:                log,
		certificateService: certificateService,
	}
}

func (h *Handler) GetCertificate(ctx context.Context, req *certificatev1.GetCertificateRequest) (*certificatev1.CertificateResponse, error) {
	const op = "handler.grpc.GetCertificate"

	log := h.log.With(
		logger.Field{Key: "op", Value: op},
		logger.Field{Key: "request_id", Value: interceptor.RequestIDFromContext(ctx)},
	)

	id, err := uuid.Parse(req.GetCertificateId())
	if err != nil {
		log.Warn("invalid certificate id", logger.Err(err))
		return nil, status.Error(codes.InvalidArgument, "invalid certificate id")
	}

	cert, err := h.certificateService.GetCertificateByID(ctx, id)
	if err != nil {
		return nil, toGRPCError(log, err)
	}

	return toProtoCertificate(cert), nil
}

func (h *Handler) GetProductCertificates(ctx context.Context, req *certificatev1.GetProductCertificatesRequest) (*certificatev1.GetProductCertificatesResponse, error) {
	const op = "handler.grpc.GetProductCertificates"

	log := h.log.With(
		logger.Field{Key: "op", Value: op},
		logger.Field{Key: "request_id", Value: interceptor.RequestIDFromContext(ctx)},
	)

	productID, err := uuid.Parse(req.GetProductId())
	if err != nil {
		log.Warn("invalid product id", logger.Err(err))
		return nil, status.Error(codes.InvalidArgument, "invalid product id")
	}

	certs, err := h.certificateService.GetProductCertificates(ctx, productID)
	if err != nil {
		return nil, toGRPCError(log, err)
	}

	resp := &certificatev1.GetProductCertificatesResponse{
		Certificates: make([]*certificatev1.CertificateResponse, 0, len(certs)),
	}
	for i := range certs {
		resp.Certificates = append(resp.Certificates, toProtoCertificate(&certs[i]))
	}

	return resp, nil
}

func (h *Handler) VerifyProductCertificates(ctx context.Context, req *certificatev1.VerifyProductCertificatesRequest) (*certificatev1.VerificationResultResponse, error) {
	const op = "handler.grpc.VerifyProductCertificates"

	log := h.log.With(
		logger.Field{Key: "op", Value: op},
		logger.Field{Key: "request_id", Value: interceptor.RequestIDFromContext(ctx)},
		logger.Field{Key: "grpc_request_id", Value: req.GetRequestId()},
	)

	// Fail closed: an empty check must not be reported as "everything is valid".
	if len(req.GetProductIds()) == 0 {
		log.Warn("empty product ids")
		return nil, status.Error(codes.InvalidArgument, "product_ids is required")
	}

	productIDs := make([]uuid.UUID, 0, len(req.GetProductIds()))
	for _, raw := range req.GetProductIds() {
		id, err := uuid.Parse(raw)
		if err != nil {
			log.Warn("invalid product id", logger.Err(err))
			return nil, status.Error(codes.InvalidArgument, "invalid product id")
		}
		productIDs = append(productIDs, id)
	}

	result, err := h.certificateService.VerifyProductCertificates(ctx, productIDs)
	if err != nil {
		return nil, toGRPCError(log, err)
	}

	resp := &certificatev1.VerificationResultResponse{
		AllValid: result.AllValid,
		Results:  make([]*certificatev1.ProductVerification, 0, len(result.Results)),
	}
	for _, r := range result.Results {
		resp.Results = append(resp.Results, toProtoProductVerification(r))
	}

	return resp, nil
}

func (h *Handler) VerifyCertificate(ctx context.Context, req *certificatev1.VerifyCertificateRequest) (*certificatev1.VerificationResultResponse, error) {
	const op = "handler.grpc.VerifyCertificate"

	log := h.log.With(
		logger.Field{Key: "op", Value: op},
		logger.Field{Key: "request_id", Value: interceptor.RequestIDFromContext(ctx)},
		logger.Field{Key: "grpc_request_id", Value: req.GetRequestId()},
	)

	id, err := uuid.Parse(req.GetCertificateId())
	if err != nil {
		log.Warn("invalid certificate id", logger.Err(err))
		return nil, status.Error(codes.InvalidArgument, "invalid certificate id")
	}

	result, err := h.certificateService.VerifySingleCertificate(ctx, id)
	if err != nil {
		return nil, toGRPCError(log, err)
	}

	// The proto contract reuses VerificationResultResponse for a single certificate:
	// all_valid mirrors has_valid_certificate and results holds exactly one entry.
	// product_id stays empty because the check is not bound to any product.
	// A missing certificate is a valid answer (reason=not_found), not a transport error.
	verification := &certificatev1.ProductVerification{
		HasValidCertificate: result.Valid,
		CertificateId:       result.CertificateID.String(),
		Reason:              result.Reason,
	}
	if result.ExpiresAt != nil {
		verification.ExpiresAt = result.ExpiresAt.UTC().Format(dateLayout)
	}

	return &certificatev1.VerificationResultResponse{
		AllValid: result.Valid,
		Results:  []*certificatev1.ProductVerification{verification},
	}, nil
}

// toGRPCError maps service errors to gRPC codes (see grpc_contracts.md §4):
// NOT_FOUND — entity does not exist, FAILED_PRECONDITION — business rule violated,
// INVALID_ARGUMENT — malformed input, INTERNAL — everything else.
// Details of internal errors are logged and never sent to the caller.
func toGRPCError(log logger.Logger, err error) error {
	switch {
	case errors.Is(err, service.ErrCertificateNotFound):
		log.Warn("certificate not found", logger.Err(err))
		return status.Error(codes.NotFound, "certificate not found")
	case errors.Is(err, service.ErrForbidden):
		log.Warn("forbidden", logger.Err(err))
		return status.Error(codes.PermissionDenied, "permission denied")
	case errors.Is(err, service.ErrInvalidStatusTransition),
		errors.Is(err, service.ErrCertificateCannotBeModified),
		errors.Is(err, service.ErrCertificateCannotBeDeleted),
		errors.Is(err, service.ErrLinkAlreadyExists):
		log.Warn("business rule violated", logger.Err(err))
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, service.ErrBadRequest):
		log.Warn("bad request", logger.Err(err))
		return status.Error(codes.InvalidArgument, "bad request")
	default:
		log.Error("internal server error", logger.Err(err))
		return status.Error(codes.Internal, "internal error")
	}
}
