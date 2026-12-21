package certificatetype_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	certificatetypeservice "github.com/leyl1ne/CertificateService/internal/service/certificatetype"
	certtypehandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificatetype"
	"github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificatetype/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func setupUnitRouter(h *certtypehandler.Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/admin/certificate-types", h.ListCertificateTypes())
	r.POST("/admin/certificate-types", h.CreateCertificateType())
	return r
}

func TestCertificateTypeHandler_ListCertificateTypes_Unit(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		mockSvc := mocks.NewCertificateTypeService(t)
		id := uuid.New()
		desc := "Quality cert"
		mockSvc.On("ListCertificateTypes", mock.Anything).Return([]certificatetypeservice.CertificateTypeOutput{
			{ID: id, Code: "quality", Name: "Quality", Description: &desc, IsActive: true},
		}, nil).Once()

		r := setupUnitRouter(certtypehandler.NewHandler(testDiscardLogger(t), mockSvc))
		req := httptest.NewRequest(http.MethodGet, "/admin/certificate-types", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		var resp certtypehandler.CertificateTypeListResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Len(t, resp.Types, 1)
		assert.Equal(t, "quality", resp.Types[0].Code)
		assert.Equal(t, "Quality", resp.Types[0].Name)
		assert.True(t, resp.Types[0].IsActive)
	})
}

func TestCertificateTypeHandler_CreateCertificateType_Unit(t *testing.T) {
	t.Run("success - 201", func(t *testing.T) {
		mockSvc := mocks.NewCertificateTypeService(t)
		id := uuid.New()
		mockSvc.On("CreateCertificateType", mock.Anything, certificatetypeservice.CreateCertificateTypeInput{
			Code: "organic",
			Name: "Organic",
		}).Return(&certificatetypeservice.CertificateTypeOutput{
			ID:       id,
			Code:     "organic",
			Name:     "Organic",
			IsActive: true,
		}, nil).Once()

		r := setupUnitRouter(certtypehandler.NewHandler(testDiscardLogger(t), mockSvc))
		body, _ := json.Marshal(map[string]any{"code": "organic", "name": "Organic"})
		req := httptest.NewRequest(http.MethodPost, "/admin/certificate-types", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		var resp certtypehandler.CertificateTypeResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, id, resp.ID)
		assert.Equal(t, "organic", resp.Code)
	})

	t.Run("validation error - invalid code returns 422 with snake_case field", func(t *testing.T) {
		mockSvc := mocks.NewCertificateTypeService(t)
		r := setupUnitRouter(certtypehandler.NewHandler(testDiscardLogger(t), mockSvc))

		body, _ := json.Marshal(map[string]any{"code": "unknown", "name": "Unknown"})
		req := httptest.NewRequest(http.MethodPost, "/admin/certificate-types", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		var resp map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		fields := resp["fields"].(map[string]any)
		assert.Equal(t, "invalid value", fields["code"])
	})
}
