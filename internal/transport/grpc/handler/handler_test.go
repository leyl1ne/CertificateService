package handler_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	certificatev1 "github.com/leyl1ne/CertificateService/api/proto/certificate/v1"
	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
	"github.com/leyl1ne/CertificateService/internal/service"
	certificateservice "github.com/leyl1ne/CertificateService/internal/service/certificate"
	grpchandler "github.com/leyl1ne/CertificateService/internal/transport/grpc/handler"
	"github.com/leyl1ne/CertificateService/internal/transport/grpc/handler/mocks"
	"github.com/leyl1ne/CertificateService/pkg/logger"
	"github.com/leyl1ne/CertificateService/pkg/logger/zl"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func testDiscardLogger(t *testing.T) logger.Logger {
	t.Helper()

	l, err := zl.NewZerologLogger(logger.Config{Level: "debug", Format: "", Output: "discard"})
	require.NoError(t, err)
	return l
}

func sampleCertificateOutput() *certificateservice.CertificateOutput {
	verifiedBy := uuid.New()
	verifiedAt := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)

	return &certificateservice.CertificateOutput{
		ID:                uuid.New(),
		CompanyID:         uuid.New(),
		CertificateType:   "organic",
		CertificateNumber: "REG-2026-001",
		IssuedBy:          "Rosselkhoznadzor",
		IssuedAt:          time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		ExpiresAt:         time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		Status:            certificatemodel.StatusVerified,
		Source:            certificatemodel.SourceExternalRegistry,
		FileURL:           "s3://certs/reg.pdf",
		VerifiedBy:        &verifiedBy,
		VerifiedAt:        &verifiedAt,
		UploadedBy:        uuid.New(),
		CreatedAt:         time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
		UpdatedAt:         time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC),
	}
}

// --- GetCertificate ---

func TestHandler_GetCertificate(t *testing.T) {
	cert := sampleCertificateOutput()

	t.Run("success — maps all fields to proto", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		mockSvc.On("GetCertificateByID", mock.Anything, cert.ID).Return(cert, nil).Once()

		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)
		resp, err := h.GetCertificate(context.Background(), &certificatev1.GetCertificateRequest{
			CertificateId: cert.ID.String(),
		})

		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, cert.ID.String(), resp.Id)
		assert.Equal(t, cert.CompanyID.String(), resp.CompanyId)
		assert.Equal(t, certificatev1.CertificateType_CERTIFICATE_TYPE_ORGANIC, resp.Type)
		assert.Equal(t, "REG-2026-001", resp.CertificateNumber)
		assert.Equal(t, "2026-01-01", resp.IssuedAt)
		assert.Equal(t, "2027-01-01", resp.ExpiresAt)
		assert.Equal(t, certificatev1.CertificateStatus_CERTIFICATE_STATUS_VERIFIED, resp.Status)
		assert.Equal(t, "external_registry", resp.Source)
		assert.Equal(t, cert.VerifiedBy.String(), resp.VerifiedBy)
		assert.Empty(t, resp.RejectedReason)
		assert.Empty(t, resp.RevokedReason)
	})

	t.Run("invalid uuid — INVALID_ARGUMENT", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)

		_, err := h.GetCertificate(context.Background(), &certificatev1.GetCertificateRequest{
			CertificateId: "not-a-uuid",
		})

		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("not found — NOT_FOUND", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		mockSvc.On("GetCertificateByID", mock.Anything, mock.Anything).
			Return(nil, service.ErrCertificateNotFound).Once()

		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)
		_, err := h.GetCertificate(context.Background(), &certificatev1.GetCertificateRequest{
			CertificateId: uuid.NewString(),
		})

		require.Error(t, err)
		assert.Equal(t, codes.NotFound, status.Code(err))
	})
}

// --- GetProductCertificates ---

func TestHandler_GetProductCertificates(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		productID := uuid.New()
		mockSvc := mocks.NewCertificateService(t)
		mockSvc.On("GetProductCertificates", mock.Anything, productID).
			Return([]certificateservice.CertificateOutput{*sampleCertificateOutput()}, nil).Once()

		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)
		resp, err := h.GetProductCertificates(context.Background(), &certificatev1.GetProductCertificatesRequest{
			ProductId: productID.String(),
		})

		require.NoError(t, err)
		require.Len(t, resp.Certificates, 1)
	})

	t.Run("invalid uuid — INVALID_ARGUMENT", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)

		_, err := h.GetProductCertificates(context.Background(), &certificatev1.GetProductCertificatesRequest{
			ProductId: "not-a-uuid",
		})

		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})
}

// --- VerifyProductCertificates ---

func TestHandler_VerifyProductCertificates(t *testing.T) {
	t.Run("success — all invalid", func(t *testing.T) {
		p1 := uuid.New()
		p2 := uuid.New()

		mockSvc := mocks.NewCertificateService(t)
		mockSvc.On("VerifyProductCertificates", mock.Anything, []uuid.UUID{p1, p2}).
			Return(&certificateservice.ProductCertificatesVerificationOutput{
				AllValid: false,
				Results: []certificateservice.ProductVerificationOutput{
					{ProductID: p1, HasValidCertificate: true, Reason: ""},
					{ProductID: p2, HasValidCertificate: false, Reason: "no_certificate"},
				},
			}, nil).Once()

		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)
		resp, err := h.VerifyProductCertificates(context.Background(), &certificatev1.VerifyProductCertificatesRequest{
			RequestId:  uuid.NewString(),
			ProductIds: []string{p1.String(), p2.String()},
		})

		require.NoError(t, err)
		assert.False(t, resp.AllValid)
		require.Len(t, resp.Results, 2)
		assert.True(t, resp.Results[0].HasValidCertificate)
		assert.Equal(t, "no_certificate", resp.Results[1].Reason)
	})

	t.Run("empty product_ids — INVALID_ARGUMENT (fail closed)", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)

		_, err := h.VerifyProductCertificates(context.Background(), &certificatev1.VerifyProductCertificatesRequest{})

		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("one invalid uuid — INVALID_ARGUMENT", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)

		_, err := h.VerifyProductCertificates(context.Background(), &certificatev1.VerifyProductCertificatesRequest{
			ProductIds: []string{uuid.NewString(), "not-a-uuid"},
		})

		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})
}

// --- VerifyCertificate ---

func TestHandler_VerifyCertificate(t *testing.T) {
	t.Run("valid certificate — all_valid=true", func(t *testing.T) {
		certID := uuid.New()
		expires := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

		mockSvc := mocks.NewCertificateService(t)
		mockSvc.On("VerifySingleCertificate", mock.Anything, certID).
			Return(&certificateservice.SingleCertificateVerificationOutput{
				Valid:         true,
				CertificateID: certID,
				Status:        certificatemodel.StatusVerified,
				ExpiresAt:     &expires,
				Reason:        "valid",
			}, nil).Once()

		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)
		resp, err := h.VerifyCertificate(context.Background(), &certificatev1.VerifyCertificateRequest{
			RequestId:     uuid.NewString(),
			CertificateId: certID.String(),
		})

		require.NoError(t, err)
		assert.True(t, resp.AllValid)
		require.Len(t, resp.Results, 1)
		assert.Equal(t, "valid", resp.Results[0].Reason)
		assert.Equal(t, "2027-01-01", resp.Results[0].ExpiresAt)
	})

	t.Run("missing certificate — valid answer with reason=not_found", func(t *testing.T) {
		certID := uuid.New()

		mockSvc := mocks.NewCertificateService(t)
		mockSvc.On("VerifySingleCertificate", mock.Anything, certID).
			Return(&certificateservice.SingleCertificateVerificationOutput{
				Valid:         false,
				CertificateID: certID,
				Reason:        "not_found",
			}, nil).Once()

		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)
		resp, err := h.VerifyCertificate(context.Background(), &certificatev1.VerifyCertificateRequest{
			CertificateId: certID.String(),
		})

		require.NoError(t, err)
		assert.False(t, resp.AllValid)
		require.Len(t, resp.Results, 1)
		assert.Equal(t, "not_found", resp.Results[0].Reason)
	})

	t.Run("invalid uuid — INVALID_ARGUMENT", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		h := grpchandler.NewHandler(testDiscardLogger(t), mockSvc)

		_, err := h.VerifyCertificate(context.Background(), &certificatev1.VerifyCertificateRequest{
			CertificateId: "not-a-uuid",
		})

		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})
}
