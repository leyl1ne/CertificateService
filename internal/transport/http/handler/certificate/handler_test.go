package certificate_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
	"github.com/leyl1ne/CertificateService/internal/service"
	certificateservice "github.com/leyl1ne/CertificateService/internal/service/certificate"
	certhandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificate"
	"github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificate/mocks"
	certtypehandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificatetype"
	docshandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/docs"
	healthhandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/health"
	"github.com/leyl1ne/CertificateService/internal/transport/http/router"
	"github.com/leyl1ne/CertificateService/pkg/httpserver"
	"github.com/leyl1ne/CertificateService/pkg/logger"
	"github.com/leyl1ne/CertificateService/pkg/logger/zl"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func testDiscardLogger(t *testing.T) logger.Logger {
	t.Helper()
	l, err := zl.NewZerologLogger(logger.Config{Level: "debug", Format: "", Output: "discard"})
	require.NoError(t, err)
	return l
}

func setupCertUnitRouter(h *certhandler.Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/certificates", h.ListCertificates())
	r.POST("/certificates", h.UploadCertificate())
	r.GET("/certificates/expiring", h.ListExpiringCertificates())
	r.GET("/certificates/:id", h.GetCertificate())
	r.PATCH("/certificates/:id", h.UpdateCertificate())
	r.DELETE("/certificates/:id", h.DeleteCertificate())
	r.POST("/certificates/:id/products", h.LinkCertificateToProduct())
	r.POST("/certificates/:id/verify", h.VerifyCertificate())
	r.POST("/certificates/:id/revoke", h.RevokeCertificate())
	return r
}

func sampleCertOutput() *certificateservice.CertificateOutput {
	now := time.Now().UTC()
	return &certificateservice.CertificateOutput{
		ID:                uuid.New(),
		CompanyID:         uuid.New(),
		CertificateType:   "quality",
		CertificateNumber: "EAC-2026-001",
		IssuedBy:          "Rosselkhoznadzor",
		IssuedAt:          time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		ExpiresAt:         time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		Status:            certificatemodel.StatusSelfDeclared,
		Source:            certificatemodel.SourceSelfDeclared,
		FileURL:           "s3://certs/eac.pdf",
		UploadedBy:        uuid.New(),
		CreatedAt:         now,
		UpdatedAt:         now,
	}
}

func TestRouter_SetupRouter_NoRouteConflictAndRouting(t *testing.T) {
	mockCertSvc := mocks.NewCertificateService(t)
	log := testDiscardLogger(t)

	docsH, err := docshandler.NewDocsHandler()
	require.NoError(t, err)

	// Verify /certificates/expiring resolves to ListExpiringCertificates, NOT GetCertificate(:id="expiring")
	mockCertSvc.On("ListExpiringCertificates", mock.Anything, 30).
		Return(&certificateservice.CertificateListOutput{
			Certificates: []certificateservice.CertificateOutput{*sampleCertOutput()},
			Total:        1,
		}, nil).Once()

	r := router.SetupRouter(log, router.Handlers{
		CertificateHandler:     certhandler.NewHandler(log, mockCertSvc),
		CertificateTypeHandler: certtypehandler.NewHandler(log, nil),
		DocsHandler:            docsH,
		HealthHandler:          healthhandler.NewHealthHandler("Certificate Service", "1.0.0", "test"),
	}, httpserver.Config{})

	adminID := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/certificates/expiring", nil)
	req.Header.Set("X-User-ID", adminID.String())
	req.Header.Set("X-User-Role", "ADMIN")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	var resp certhandler.CertificateListResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.Total)
}

func TestCertificateHandler_UploadCertificate_Unit(t *testing.T) {
	cert := sampleCertOutput()

	t.Run("success - 201", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		mockSvc.On("UploadCertificate", mock.Anything, mock.MatchedBy(func(in certificateservice.UploadCertificateInput) bool {
			return in.CertificateType == "quality" && in.CertificateNumber == "EAC-2026-001"
		})).Return(cert, nil).Once()

		r := setupCertUnitRouter(certhandler.NewHandler(testDiscardLogger(t), mockSvc))
		body, _ := json.Marshal(map[string]any{
			"certificate_type":   "quality",
			"certificate_number": "EAC-2026-001",
			"issued_by":          "Rosselkhoznadzor",
			"issued_at":          "2026-01-01",
			"expires_at":         "2027-01-01",
			"file_url":           "s3://certs/eac.pdf",
		})
		req := httptest.NewRequest(http.MethodPost, "/certificates", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		var resp certhandler.CertificateResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, cert.ID, resp.ID)
		assert.Equal(t, "2026-01-01", resp.IssuedAt)
		assert.Equal(t, "2027-01-01", resp.ExpiresAt)
	})

	t.Run("validation error - missing certificate_type returns 422", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		r := setupCertUnitRouter(certhandler.NewHandler(testDiscardLogger(t), mockSvc))

		body, _ := json.Marshal(map[string]any{
			"certificate_number": "EAC-2026-001",
			"issued_by":          "Rosselkhoznadzor",
			"issued_at":          "2026-01-01",
			"expires_at":         "2027-01-01",
			"file_url":           "s3://certs/eac.pdf",
		})
		req := httptest.NewRequest(http.MethodPost, "/certificates", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		var resp map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		fields := resp["fields"].(map[string]any)
		assert.Equal(t, "field is required", fields["certificate_type"])
	})

	t.Run("service validation error - expires_at <= issued_at returns 422", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		mockSvc.On("UploadCertificate", mock.Anything, mock.Anything).
			Return(nil, service.ValidationError{Fields: map[string]string{"expires_at": "must be after issued_at"}}).Once()

		r := setupCertUnitRouter(certhandler.NewHandler(testDiscardLogger(t), mockSvc))
		body, _ := json.Marshal(map[string]any{
			"certificate_type":   "quality",
			"certificate_number": "EAC-2026-001",
			"issued_by":          "Org",
			"issued_at":          "2027-01-01",
			"expires_at":         "2026-01-01",
			"file_url":           "s3://certs/eac.pdf",
		})
		req := httptest.NewRequest(http.MethodPost, "/certificates", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})
}

func TestCertificateHandler_CRUDAndLifecycle_Unit(t *testing.T) {
	cert := sampleCertOutput()
	id := cert.ID

	t.Run("GET /certificates/:id - 200 detail", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		prodID := uuid.New()
		mockSvc.On("GetCertificateDetail", mock.Anything, id).Return(&certificateservice.CertificateDetailOutput{
			CertificateOutput: *cert,
			Products: []certificateservice.ProductLinkOutput{
				{ID: uuid.New(), CertificateID: id, ProductID: &prodID, CreatedAt: time.Now().UTC()},
			},
			Verifications: []certificateservice.VerificationEntryOutput{
				{ID: uuid.New(), Method: certificatemodel.VerificationMethodManual, Result: certificatemodel.VerificationResultVerified, At: time.Now().UTC()},
			},
		}, nil).Once()

		r := setupCertUnitRouter(certhandler.NewHandler(testDiscardLogger(t), mockSvc))
		req := httptest.NewRequest(http.MethodGet, "/certificates/"+id.String(), nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		var resp certhandler.CertificateDetailResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, id, resp.ID)
		assert.Len(t, resp.Products, 1)
		assert.Len(t, resp.Verifications, 1)
	})

	t.Run("GET /certificates/:id - 400 invalid uuid", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		r := setupCertUnitRouter(certhandler.NewHandler(testDiscardLogger(t), mockSvc))
		req := httptest.NewRequest(http.MethodGet, "/certificates/not-a-uuid", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("PATCH /certificates/:id - 409 conflict when verified", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		mockSvc.On("UpdateCertificate", mock.Anything, id, mock.Anything).
			Return(nil, service.ErrCertificateCannotBeModified).Once()

		r := setupCertUnitRouter(certhandler.NewHandler(testDiscardLogger(t), mockSvc))
		body, _ := json.Marshal(map[string]any{"issued_by": "Other"})
		req := httptest.NewRequest(http.MethodPatch, "/certificates/"+id.String(), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusConflict, rec.Code)
	})

	t.Run("DELETE /certificates/:id - 204", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		mockSvc.On("DeleteCertificate", mock.Anything, id).Return(nil).Once()

		r := setupCertUnitRouter(certhandler.NewHandler(testDiscardLogger(t), mockSvc))
		req := httptest.NewRequest(http.MethodDelete, "/certificates/"+id.String(), nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNoContent, rec.Code)
	})

	t.Run("POST /certificates/:id/products - 201", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		prodID := uuid.New()
		mockSvc.On("LinkCertificateToProduct", mock.Anything, id, mock.Anything).
			Return(&certificateservice.ProductLinkOutput{
				ID:            uuid.New(),
				CertificateID: id,
				ProductID:     &prodID,
				CreatedAt:     time.Now().UTC(),
			}, nil).Once()

		r := setupCertUnitRouter(certhandler.NewHandler(testDiscardLogger(t), mockSvc))
		body, _ := json.Marshal(map[string]any{"product_id": prodID.String()})
		req := httptest.NewRequest(http.MethodPost, "/certificates/"+id.String()+"/products", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
	})

	t.Run("POST /certificates/:id/verify - 200", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		verified := *cert
		verified.Status = certificatemodel.StatusVerified
		mockSvc.On("VerifyCertificate", mock.Anything, id, mock.Anything).Return(&verified, nil).Once()

		r := setupCertUnitRouter(certhandler.NewHandler(testDiscardLogger(t), mockSvc))
		body, _ := json.Marshal(map[string]any{"method": "manual", "result": "verified"})
		req := httptest.NewRequest(http.MethodPost, "/certificates/"+id.String()+"/verify", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("POST /certificates/:id/revoke - 200", func(t *testing.T) {
		mockSvc := mocks.NewCertificateService(t)
		revoked := *cert
		revoked.Status = certificatemodel.StatusRevoked
		mockSvc.On("RevokeCertificate", mock.Anything, id, "fraud").Return(&revoked, nil).Once()

		r := setupCertUnitRouter(certhandler.NewHandler(testDiscardLogger(t), mockSvc))
		body, _ := json.Marshal(map[string]any{"reason": "fraud"})
		req := httptest.NewRequest(http.MethodPost, "/certificates/"+id.String()+"/revoke", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
	})
}
