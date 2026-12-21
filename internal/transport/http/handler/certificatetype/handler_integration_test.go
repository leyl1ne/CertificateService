package certificatetype_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/leyl1ne/CertificateService/internal/model/auth"
	certificatetypemodel "github.com/leyl1ne/CertificateService/internal/model/certificatetype"
	postgresrepo "github.com/leyl1ne/CertificateService/internal/repository/postgres"
	certificatetypeservice "github.com/leyl1ne/CertificateService/internal/service/certificatetype"
	"github.com/leyl1ne/CertificateService/internal/testutils"
	certtypehandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificatetype"
	"github.com/leyl1ne/CertificateService/pkg/logger"
	"github.com/leyl1ne/CertificateService/pkg/logger/zl"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testDiscardLogger(t *testing.T) logger.Logger {
	t.Helper()
	l, err := zl.NewZerologLogger(logger.Config{Level: "debug", Format: "", Output: "discard"})
	require.NoError(t, err)
	return l
}

func setupCertificateTypeHandler(t *testing.T) (*certtypehandler.Handler, *postgresrepo.Repository) {
	t.Helper()

	db := testutils.SetupPostgres(t)
	repo := postgresrepo.NewPostgresRepository(db.Pool())
	svc := certificatetypeservice.NewService(repo)
	log := testutils.NewDiscardLogger(t)

	return certtypehandler.NewHandler(log, svc), repo
}

func setupIntegrationRouter(h *certtypehandler.Handler) *gin.Engine {
	r := testutils.SetupGin()
	r.Use(testutils.AuthMiddleware())

	r.GET("/admin/certificate-types", h.ListCertificateTypes())
	r.POST("/admin/certificate-types", h.CreateCertificateType())
	return r
}

func seedCertificateType(t *testing.T, repo *postgresrepo.Repository, code, name string) uuid.UUID {
	t.Helper()

	created, err := repo.CreateCertificateType(context.Background(), certificatetypemodel.CertificateType{
		ID:       uuid.New(),
		Code:     code,
		Name:     name,
		IsActive: true,
	})
	require.NoError(t, err)
	return created.ID
}

func TestCertificateTypeHandler_Integration(t *testing.T) {
	handler, repo := setupCertificateTypeHandler(t)

	admin := auth.User{ID: uuid.New(), Role: auth.RoleAdmin}
	seller := auth.User{ID: uuid.New(), CompanyID: uuid.New(), Role: auth.RoleSeller}

	t.Run("create success - ADMIN", func(t *testing.T) {
		r := setupIntegrationRouter(handler)
		body, _ := json.Marshal(map[string]any{
			"code":        "quality",
			"name":        "Quality Certificate",
			"description": "Food quality standard",
		})
		req := httptest.NewRequest(http.MethodPost, "/admin/certificate-types", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		testutils.ApplyUserHeaders(req.Header, admin)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		var resp certtypehandler.CertificateTypeResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.NotEqual(t, uuid.Nil, resp.ID)
		assert.Equal(t, "quality", resp.Code)
		assert.True(t, resp.IsActive)
	})

	t.Run("create conflict - duplicate code", func(t *testing.T) {
		seedCertificateType(t, repo, "organic", "Organic")
		r := setupIntegrationRouter(handler)
		body, _ := json.Marshal(map[string]any{"code": "organic", "name": "Organic 2"})
		req := httptest.NewRequest(http.MethodPost, "/admin/certificate-types", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		testutils.ApplyUserHeaders(req.Header, admin)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusConflict, rec.Code)
	})

	t.Run("create forbidden - SELLER", func(t *testing.T) {
		r := setupIntegrationRouter(handler)
		body, _ := json.Marshal(map[string]any{"code": "safety", "name": "Safety"})
		req := httptest.NewRequest(http.MethodPost, "/admin/certificate-types", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		testutils.ApplyUserHeaders(req.Header, seller)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("create validation - name too long", func(t *testing.T) {
		r := setupIntegrationRouter(handler)
		body, _ := json.Marshal(map[string]any{"code": "veterinary", "name": strings.Repeat("a", 101)})
		req := httptest.NewRequest(http.MethodPost, "/admin/certificate-types", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		testutils.ApplyUserHeaders(req.Header, admin)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("list success", func(t *testing.T) {
		r := setupIntegrationRouter(handler)
		req := httptest.NewRequest(http.MethodGet, "/admin/certificate-types", nil)
		testutils.ApplyUserHeaders(req.Header, seller)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		var resp certtypehandler.CertificateTypeListResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.GreaterOrEqual(t, len(resp.Types), 2)
	})
}
