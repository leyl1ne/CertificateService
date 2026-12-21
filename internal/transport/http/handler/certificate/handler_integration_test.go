package certificate_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/leyl1ne/CertificateService/internal/infra/registry"
	"github.com/leyl1ne/CertificateService/internal/model/auth"
	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
	postgresrepo "github.com/leyl1ne/CertificateService/internal/repository/postgres"
	certificateservice "github.com/leyl1ne/CertificateService/internal/service/certificate"
	"github.com/leyl1ne/CertificateService/internal/testutils"
	certhandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificate"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupCertificateHandler(t *testing.T) (*certhandler.Handler, *postgresrepo.Repository) {
	t.Helper()

	db := testutils.SetupPostgres(t)
	repo := postgresrepo.NewPostgresRepository(db.Pool())
	svc := certificateservice.NewService(repo, registry.NewStubClient())
	log := testutils.NewDiscardLogger(t)

	return certhandler.NewHandler(log, svc), repo
}

func setupIntegrationRouter(h *certhandler.Handler) *gin.Engine {
	r := testutils.SetupGin()
	r.Use(testutils.AuthMiddleware())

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

func TestCertificateHandler_FullLifecycle_Integration(t *testing.T) {
	handler, repo := setupCertificateHandler(t)
	r := setupIntegrationRouter(handler)

	companyA := uuid.New()
	companyB := uuid.New()
	sellerA := auth.User{ID: uuid.New(), CompanyID: companyA, Role: auth.RoleSeller}
	sellerB := auth.User{ID: uuid.New(), CompanyID: companyB, Role: auth.RoleSeller}
	admin := auth.User{ID: uuid.New(), Role: auth.RoleAdmin}
	buyer := auth.User{ID: uuid.New(), CompanyID: uuid.New(), Role: auth.RoleBuyer}

	// 1. Upload certificate (REG-* for registry lookup)
	uploadBody, _ := json.Marshal(map[string]any{
		"certificate_type":   "quality",
		"certificate_number": "REG-2026-001",
		"issued_by":          "Rosselkhoznadzor",
		"issued_at":          time.Now().UTC().AddDate(0, -1, 0).Format("2006-01-02"),
		"expires_at":         time.Now().UTC().AddDate(0, 0, 15).Format("2006-01-02"),
		"file_url":           "s3://certs/reg-2026-001.pdf",
		"file_hash":          "sha256:abc123",
	})
	req := httptest.NewRequest(http.MethodPost, "/certificates", bytes.NewReader(uploadBody))
	req.Header.Set("Content-Type", "application/json")
	testutils.ApplyUserHeaders(req.Header, sellerA)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	var created certhandler.CertificateResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	assert.Equal(t, "self_declared", created.Status)
	assert.Equal(t, companyA, created.CompanyID)

	certID := created.ID

	// 2. Buyer cannot upload
	req = httptest.NewRequest(http.MethodPost, "/certificates", bytes.NewReader(uploadBody))
	req.Header.Set("Content-Type", "application/json")
	testutils.ApplyUserHeaders(req.Header, buyer)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 3. Seller B cannot view Seller A's certificate
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/certificates/%s", certID), nil)
	testutils.ApplyUserHeaders(req.Header, sellerB)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 4. Seller A updates metadata while self_declared
	patchBody, _ := json.Marshal(map[string]any{"issued_by": "Updated Authority"})
	req = httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/certificates/%s", certID), bytes.NewReader(patchBody))
	req.Header.Set("Content-Type", "application/json")
	testutils.ApplyUserHeaders(req.Header, sellerA)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	// 5. Seller A links certificate to a product
	productID := uuid.New()
	linkBody, _ := json.Marshal(map[string]any{"product_id": productID.String()})
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/certificates/%s/products", certID), bytes.NewReader(linkBody))
	req.Header.Set("Content-Type", "application/json")
	testutils.ApplyUserHeaders(req.Header, sellerA)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	// Duplicate link -> 409
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/certificates/%s/products", certID), bytes.NewReader(linkBody))
	req.Header.Set("Content-Type", "application/json")
	testutils.ApplyUserHeaders(req.Header, sellerA)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// 6. Admin verifies via external registry stub (REG-* -> verified)
	verifyBody, _ := json.Marshal(map[string]any{"method": "registry_lookup"})
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/certificates/%s/verify", certID), bytes.NewReader(verifyBody))
	req.Header.Set("Content-Type", "application/json")
	testutils.ApplyUserHeaders(req.Header, admin)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var verified certhandler.CertificateResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &verified))
	assert.Equal(t, "verified", verified.Status)
	assert.Equal(t, "external_registry", verified.Source)

	// 7. Seller A cannot modify verified certificate -> 409
	req = httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/certificates/%s", certID), bytes.NewReader(patchBody))
	req.Header.Set("Content-Type", "application/json")
	testutils.ApplyUserHeaders(req.Header, sellerA)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// 8. Seller A cannot delete verified certificate -> 409
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/certificates/%s", certID), nil)
	testutils.ApplyUserHeaders(req.Header, sellerA)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// 9. Expiring endpoint returns this certificate within 30 days
	req = httptest.NewRequest(http.MethodGet, "/certificates/expiring?days=30", nil)
	testutils.ApplyUserHeaders(req.Header, admin)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var expiring certhandler.CertificateListResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &expiring))
	assert.Equal(t, 1, expiring.Total)
	assert.Equal(t, certID, expiring.Certificates[0].ID)

	// 10. Detail endpoint contains product link and verification history
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/certificates/%s", certID), nil)
	testutils.ApplyUserHeaders(req.Header, sellerA)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var detail certhandler.CertificateDetailResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &detail))
	assert.Len(t, detail.Products, 1)
	assert.Len(t, detail.Verifications, 1)
	assert.Equal(t, "registry_lookup", detail.Verifications[0].VerificationMethod)

	// 11. Admin revokes verified certificate
	revokeBody, _ := json.Marshal(map[string]any{"reason": "regulator_request"})
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/certificates/%s/revoke", certID), bytes.NewReader(revokeBody))
	req.Header.Set("Content-Type", "application/json")
	testutils.ApplyUserHeaders(req.Header, admin)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var revoked certhandler.CertificateResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &revoked))
	assert.Equal(t, "revoked", revoked.Status)

	// 12. Manual verification on a separate certificate, then delete after rejection
	manualCert, err := repo.CreateCertificate(context.Background(), certificatemodel.Certificate{
		ID:                uuid.New(),
		CompanyID:         companyA,
		CertificateType:   "safety",
		CertificateNumber: "MAN-001",
		IssuedBy:          "Lab",
		IssuedAt:          time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		ExpiresAt:         time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		Status:            certificatemodel.StatusSelfDeclared,
		Source:            certificatemodel.SourceSelfDeclared,
		FileURL:           "s3://certs/man.pdf",
		UploadedBy:        sellerA.ID,
	})
	require.NoError(t, err)

	rejectBody, _ := json.Marshal(map[string]any{
		"method":  "manual",
		"result":  "rejected",
		"details": "Stamp blurred",
	})
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/certificates/%s/verify", manualCert.ID), bytes.NewReader(rejectBody))
	req.Header.Set("Content-Type", "application/json")
	testutils.ApplyUserHeaders(req.Header, admin)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	// Rejected certificate CAN be deleted -> 204
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/certificates/%s", manualCert.ID), nil)
	testutils.ApplyUserHeaders(req.Header, sellerA)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNoContent, rec.Code)
}
