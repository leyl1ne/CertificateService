package certificatetype

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leyl1ne/CertificateService/internal/service"
	certificatetypeservice "github.com/leyl1ne/CertificateService/internal/service/certificatetype"
	"github.com/leyl1ne/CertificateService/internal/transport/http/middleware"
	"github.com/leyl1ne/CertificateService/internal/transport/http/response"
	"github.com/leyl1ne/CertificateService/pkg/logger"
)

//go:generate go run github.com/vektra/mockery/v2@latest --name=CertificateTypeService
type CertificateTypeService interface {
	ListCertificateTypes(ctx context.Context) ([]certificatetypeservice.CertificateTypeOutput, error)
	CreateCertificateType(ctx context.Context, input certificatetypeservice.CreateCertificateTypeInput) (*certificatetypeservice.CertificateTypeOutput, error)
}

type Handler struct {
	log                    logger.Logger
	certificateTypeService CertificateTypeService
}

func NewHandler(log logger.Logger, certificateTypeService CertificateTypeService) *Handler {
	return &Handler{
		log:                    log,
		certificateTypeService: certificateTypeService,
	}
}

// ListCertificateTypes godoc
// @Summary      List certificate types
// @Description  Returns all certificate types.
// @Tags         Admin
// @Produce      json
// @Success      200  {object}  CertificateTypeListResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /admin/certificate-types [get]
func (h *Handler) ListCertificateTypes() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificatetype.ListCertificateTypes"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		list, err := h.certificateTypeService.ListCertificateTypes(c.Request.Context())
		if err != nil {
			response.WriteInternalServerError(c)
			log.Error("internal server error", logger.Err(err))
			return
		}

		c.JSON(http.StatusOK, toCertificateTypeListResponse(list))
	}
}

// CreateCertificateType godoc
// @Summary      Create certificate type
// @Description  Creates a new certificate type. ADMIN only.
// @Tags         Admin
// @Security     basicAuth
// @Accept       json
// @Produce      json
// @Param        request  body      CreateCertificateTypeRequest  true  "Certificate type data"
// @Success      201  {object}  CertificateTypeResponse
// @Failure      400  {object}  response.ErrorResponse
// @Failure      403  {object}  response.ErrorResponse
// @Failure      409  {object}  response.ErrorResponse
// @Failure      422  {object}  response.ValidationErrorResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /admin/certificate-types [post]
func (h *Handler) CreateCertificateType() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificatetype.CreateCertificateType"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		var req CreateCertificateTypeRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.WriteBindError(c, err)
			log.Warn("invalid request body", logger.Err(err))
			return
		}

		ct, err := h.certificateTypeService.CreateCertificateType(c.Request.Context(), req.ToInput())
		if err != nil {
			var ve service.ValidationError
			switch {
			case errors.Is(err, service.ErrForbidden):
				response.WriteError(c, http.StatusForbidden, "forbidden")
				log.Warn("forbidden", logger.Err(err))
				return
			case errors.Is(err, service.ErrCertificateTypeAlreadyExists):
				response.WriteError(c, http.StatusConflict, "certificate type already exists")
				log.Warn("certificate type already exists", logger.Err(err))
				return
			case errors.As(err, &ve):
				response.WriteServiceValidationError(c, ve)
				log.Warn("validation failed", logger.Err(err))
				return
			default:
				response.WriteInternalServerError(c)
				log.Error("internal server error", logger.Err(err))
				return
			}
		}

		c.JSON(http.StatusCreated, toCertificateTypeResponse(ct))
	}
}
