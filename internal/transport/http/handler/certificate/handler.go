package certificate

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/leyl1ne/CertificateService/internal/service"
	certificateservice "github.com/leyl1ne/CertificateService/internal/service/certificate"
	"github.com/leyl1ne/CertificateService/internal/transport/http/middleware"
	"github.com/leyl1ne/CertificateService/internal/transport/http/response"
	"github.com/leyl1ne/CertificateService/pkg/logger"
)

//go:generate go run github.com/vektra/mockery/v2@latest --name=CertificateService
type CertificateService interface {
	UploadCertificate(ctx context.Context, input certificateservice.UploadCertificateInput) (*certificateservice.CertificateOutput, error)
	GetCertificateByID(ctx context.Context, id uuid.UUID) (*certificateservice.CertificateOutput, error)
	GetCertificateDetail(ctx context.Context, id uuid.UUID) (*certificateservice.CertificateDetailOutput, error)
	ListCertificates(ctx context.Context, filter certificateservice.CertificateFilter, page, limit int) (*certificateservice.CertificateListOutput, error)
	ListExpiringCertificates(ctx context.Context, days int) (*certificateservice.CertificateListOutput, error)
	UpdateCertificate(ctx context.Context, id uuid.UUID, input certificateservice.UpdateCertificateInput) (*certificateservice.CertificateOutput, error)
	DeleteCertificate(ctx context.Context, id uuid.UUID) error
	LinkCertificateToProduct(ctx context.Context, certificateID uuid.UUID, input certificateservice.LinkProductInput) (*certificateservice.ProductLinkOutput, error)
	VerifyCertificate(ctx context.Context, id uuid.UUID, input certificateservice.VerifyCertificateInput) (*certificateservice.CertificateOutput, error)
	RevokeCertificate(ctx context.Context, id uuid.UUID, reason string) (*certificateservice.CertificateOutput, error)
}

type Handler struct {
	log                logger.Logger
	certificateService CertificateService
}

func NewHandler(log logger.Logger, certificateService CertificateService) *Handler {
	return &Handler{
		log:                log,
		certificateService: certificateService,
	}
}

// ListCertificates godoc
// @Summary      List certificates
// @Description  SELLER sees certificates of their company. ADMIN sees all. Supports filtering by status, type, and expiring_in_days.
// @Tags         Certificates
// @Security     basicAuth
// @Produce      json
// @Param        status           query     string  false  "Filter by status"
// @Param        type             query     string  false  "Filter by certificate type"
// @Param        expiring_in_days query     int     false  "Certificates expiring within N days"
// @Param        page             query     int     false  "Page number"    default(1)
// @Param        limit            query     int     false  "Items per page" default(20)
// @Success      200  {object}  CertificateListResponse
// @Failure      401  {object}  response.ErrorResponse
// @Failure      403  {object}  response.ErrorResponse
// @Failure      422  {object}  response.ValidationErrorResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /certificates [get]
func (h *Handler) ListCertificates() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificate.ListCertificates"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		var query ListCertificatesQuery
		if err := c.ShouldBindQuery(&query); err != nil {
			response.WriteBindError(c, err)
			log.Warn("invalid query parameters", logger.Err(err))
			return
		}

		if query.Page == 0 {
			query.Page = 1
		}
		if query.Limit == 0 {
			query.Limit = 20
		}

		result, err := h.certificateService.ListCertificates(c.Request.Context(), query.ToFilter(), query.Page, query.Limit)
		if err != nil {
			var ve service.ValidationError
			switch {
			case errors.Is(err, service.ErrForbidden):
				response.WriteError(c, http.StatusForbidden, "forbidden")
				log.Warn("forbidden", logger.Err(err))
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

		c.JSON(http.StatusOK, toCertificateListResponse(result, query.Page, query.Limit))
	}
}

// UploadCertificate godoc
// @Summary      Upload certificate
// @Description  SELLER uploads certificate metadata and S3 file_url. Initial status: self_declared.
// @Tags         Certificates
// @Security     basicAuth
// @Accept       json
// @Produce      json
// @Param        request  body      UploadCertificateRequest  true  "Certificate metadata"
// @Success      201  {object}  CertificateResponse
// @Failure      400  {object}  response.ErrorResponse
// @Failure      401  {object}  response.ErrorResponse
// @Failure      403  {object}  response.ErrorResponse
// @Failure      409  {object}  response.ErrorResponse
// @Failure      422  {object}  response.ValidationErrorResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /certificates [post]
func (h *Handler) UploadCertificate() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificate.UploadCertificate"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		var req UploadCertificateRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.WriteBindError(c, err)
			log.Warn("invalid request body", logger.Err(err))
			return
		}

		input, err := req.ToInput()
		if err != nil {
			response.WriteError(c, http.StatusBadRequest, "invalid date format")
			log.Warn("invalid date format", logger.Err(err))
			return
		}

		cert, err := h.certificateService.UploadCertificate(c.Request.Context(), input)
		if err != nil {
			var ve service.ValidationError
			switch {
			case errors.Is(err, service.ErrForbidden):
				response.WriteError(c, http.StatusForbidden, "forbidden")
				log.Warn("forbidden", logger.Err(err))
				return
			case errors.Is(err, service.ErrCertificateTypeInactive):
				response.WriteError(c, http.StatusConflict, "certificate type is inactive")
				log.Warn("certificate type inactive", logger.Err(err))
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

		c.JSON(http.StatusCreated, toCertificateResponse(cert))
	}
}

// ListExpiringCertificates godoc
// @Summary      List expiring certificates
// @Description  Returns verified certificates with expires_at < now() + N days. ADMIN only.
// @Tags         Certificates
// @Security     basicAuth
// @Produce      json
// @Param        days  query     int  false  "Days threshold"  default(30)
// @Success      200  {object}  CertificateListResponse
// @Failure      401  {object}  response.ErrorResponse
// @Failure      403  {object}  response.ErrorResponse
// @Failure      422  {object}  response.ValidationErrorResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /certificates/expiring [get]
func (h *Handler) ListExpiringCertificates() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificate.ListExpiringCertificates"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		var query ListExpiringQuery
		if err := c.ShouldBindQuery(&query); err != nil {
			response.WriteBindError(c, err)
			log.Warn("invalid query parameters", logger.Err(err))
			return
		}

		days := query.Days
		if days == 0 {
			days = 30
		}

		result, err := h.certificateService.ListExpiringCertificates(c.Request.Context(), days)
		if err != nil {
			var ve service.ValidationError
			switch {
			case errors.Is(err, service.ErrForbidden):
				response.WriteError(c, http.StatusForbidden, "forbidden")
				log.Warn("forbidden", logger.Err(err))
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

		c.JSON(http.StatusOK, toCertificateListResponse(result, 1, max(result.Total, 20)))
	}
}

// GetCertificate godoc
// @Summary      Get certificate by ID
// @Description  Returns certificate details including linked products and verification history.
// @Tags         Certificates
// @Security     basicAuth
// @Produce      json
// @Param        id  path  string  true  "Certificate ID (UUID)"
// @Success      200  {object}  CertificateDetailResponse
// @Failure      400  {object}  response.ErrorResponse
// @Failure      403  {object}  response.ErrorResponse
// @Failure      404  {object}  response.ErrorResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /certificates/{id} [get]
func (h *Handler) GetCertificate() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificate.GetCertificate"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			response.WriteError(c, http.StatusBadRequest, "invalid certificate id")
			log.Warn("invalid certificate id", logger.Err(err))
			return
		}

		cert, err := h.certificateService.GetCertificateDetail(c.Request.Context(), id)
		if err != nil {
			switch {
			case errors.Is(err, service.ErrForbidden):
				response.WriteError(c, http.StatusForbidden, "forbidden")
				log.Warn("forbidden", logger.Err(err))
				return
			case errors.Is(err, service.ErrCertificateNotFound):
				response.WriteError(c, http.StatusNotFound, "certificate not found")
				log.Warn("certificate not found", logger.Err(err))
				return
			default:
				response.WriteInternalServerError(c)
				log.Error("internal server error", logger.Err(err))
				return
			}
		}

		c.JSON(http.StatusOK, toCertificateDetailResponse(cert))
	}
}

// UpdateCertificate godoc
// @Summary      Update certificate metadata
// @Description  SELLER can update metadata only while status=self_declared.
// @Tags         Certificates
// @Security     basicAuth
// @Accept       json
// @Produce      json
// @Param        id       path      string                    true  "Certificate ID (UUID)"
// @Param        request  body      UpdateCertificateRequest  true  "Fields to update"
// @Success      200  {object}  CertificateResponse
// @Failure      400  {object}  response.ErrorResponse
// @Failure      403  {object}  response.ErrorResponse
// @Failure      404  {object}  response.ErrorResponse
// @Failure      409  {object}  response.ErrorResponse
// @Failure      422  {object}  response.ValidationErrorResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /certificates/{id} [patch]
func (h *Handler) UpdateCertificate() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificate.UpdateCertificate"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			response.WriteError(c, http.StatusBadRequest, "invalid certificate id")
			log.Warn("invalid certificate id", logger.Err(err))
			return
		}

		var req UpdateCertificateRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.WriteBindError(c, err)
			log.Warn("invalid request body", logger.Err(err))
			return
		}

		input, err := req.ToInput()
		if err != nil {
			response.WriteError(c, http.StatusBadRequest, "invalid date format")
			log.Warn("invalid date format", logger.Err(err))
			return
		}

		cert, err := h.certificateService.UpdateCertificate(c.Request.Context(), id, input)
		if err != nil {
			var ve service.ValidationError
			switch {
			case errors.Is(err, service.ErrForbidden):
				response.WriteError(c, http.StatusForbidden, "forbidden")
				log.Warn("forbidden", logger.Err(err))
				return
			case errors.Is(err, service.ErrCertificateNotFound):
				response.WriteError(c, http.StatusNotFound, "certificate not found")
				log.Warn("certificate not found", logger.Err(err))
				return
			case errors.Is(err, service.ErrCertificateCannotBeModified):
				response.WriteError(c, http.StatusConflict, "certificate cannot be modified in current status")
				log.Warn("certificate cannot be modified", logger.Err(err))
				return
			case errors.Is(err, service.ErrNothingToUpdate):
				response.WriteError(c, http.StatusBadRequest, "nothing to update")
				log.Warn("nothing to update", logger.Err(err))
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

		c.JSON(http.StatusOK, toCertificateResponse(cert))
	}
}

// DeleteCertificate godoc
// @Summary      Delete certificate
// @Description  Deletes a certificate. Only allowed for self_declared and rejected statuses.
// @Tags         Certificates
// @Security     basicAuth
// @Param        id  path  string  true  "Certificate ID (UUID)"
// @Success      204
// @Failure      400  {object}  response.ErrorResponse
// @Failure      403  {object}  response.ErrorResponse
// @Failure      404  {object}  response.ErrorResponse
// @Failure      409  {object}  response.ErrorResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /certificates/{id} [delete]
func (h *Handler) DeleteCertificate() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificate.DeleteCertificate"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			response.WriteError(c, http.StatusBadRequest, "invalid certificate id")
			log.Warn("invalid certificate id", logger.Err(err))
			return
		}

		if err := h.certificateService.DeleteCertificate(c.Request.Context(), id); err != nil {
			switch {
			case errors.Is(err, service.ErrForbidden):
				response.WriteError(c, http.StatusForbidden, "forbidden")
				log.Warn("forbidden", logger.Err(err))
				return
			case errors.Is(err, service.ErrCertificateNotFound):
				response.WriteError(c, http.StatusNotFound, "certificate not found")
				log.Warn("certificate not found", logger.Err(err))
				return
			case errors.Is(err, service.ErrCertificateCannotBeDeleted):
				response.WriteError(c, http.StatusConflict, "certificate cannot be deleted in current status")
				log.Warn("certificate cannot be deleted", logger.Err(err))
				return
			default:
				response.WriteInternalServerError(c)
				log.Error("internal server error", logger.Err(err))
				return
			}
		}

		c.Status(http.StatusNoContent)
	}
}

// LinkCertificateToProduct godoc
// @Summary      Link certificate to product or category
// @Description  Links a certificate to a product_id and/or category_id. SELLER can link only own company certificates.
// @Tags         Certificates
// @Security     basicAuth
// @Accept       json
// @Produce      json
// @Param        id       path      string             true  "Certificate ID (UUID)"
// @Param        request  body      LinkProductRequest true  "Product or category link"
// @Success      201  {object}  CertificateProductLinkResponse
// @Failure      400  {object}  response.ErrorResponse
// @Failure      403  {object}  response.ErrorResponse
// @Failure      404  {object}  response.ErrorResponse
// @Failure      409  {object}  response.ErrorResponse
// @Failure      422  {object}  response.ValidationErrorResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /certificates/{id}/products [post]
func (h *Handler) LinkCertificateToProduct() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificate.LinkCertificateToProduct"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			response.WriteError(c, http.StatusBadRequest, "invalid certificate id")
			log.Warn("invalid certificate id", logger.Err(err))
			return
		}

		var req LinkProductRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.WriteBindError(c, err)
			log.Warn("invalid request body", logger.Err(err))
			return
		}

		input, err := req.ToInput()
		if err != nil {
			response.WriteError(c, http.StatusBadRequest, "invalid product_id or category_id")
			log.Warn("invalid uuid", logger.Err(err))
			return
		}

		link, err := h.certificateService.LinkCertificateToProduct(c.Request.Context(), id, input)
		if err != nil {
			var ve service.ValidationError
			switch {
			case errors.Is(err, service.ErrForbidden):
				response.WriteError(c, http.StatusForbidden, "forbidden")
				log.Warn("forbidden", logger.Err(err))
				return
			case errors.Is(err, service.ErrCertificateNotFound):
				response.WriteError(c, http.StatusNotFound, "certificate not found")
				log.Warn("certificate not found", logger.Err(err))
				return
			case errors.Is(err, service.ErrLinkAlreadyExists):
				response.WriteError(c, http.StatusConflict, "certificate product link already exists")
				log.Warn("link already exists", logger.Err(err))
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

		c.JSON(http.StatusCreated, toProductLinkResponse(link))
	}
}

// VerifyCertificate godoc
// @Summary      Verify certificate (ADMIN)
// @Description  Runs manual or registry_lookup verification. Transitions self_declared -> verified | rejected.
// @Tags         Verification
// @Security     basicAuth
// @Accept       json
// @Produce      json
// @Param        id       path      string                    true  "Certificate ID (UUID)"
// @Param        request  body      VerifyCertificateRequest  true  "Verification data"
// @Success      200  {object}  CertificateResponse
// @Failure      400  {object}  response.ErrorResponse
// @Failure      403  {object}  response.ErrorResponse
// @Failure      404  {object}  response.ErrorResponse
// @Failure      409  {object}  response.ErrorResponse
// @Failure      422  {object}  response.ValidationErrorResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /certificates/{id}/verify [post]
func (h *Handler) VerifyCertificate() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificate.VerifyCertificate"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			response.WriteError(c, http.StatusBadRequest, "invalid certificate id")
			log.Warn("invalid certificate id", logger.Err(err))
			return
		}

		var req VerifyCertificateRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.WriteBindError(c, err)
			log.Warn("invalid request body", logger.Err(err))
			return
		}

		cert, err := h.certificateService.VerifyCertificate(c.Request.Context(), id, req.ToInput())
		if err != nil {
			var ve service.ValidationError
			switch {
			case errors.Is(err, service.ErrForbidden):
				response.WriteError(c, http.StatusForbidden, "forbidden")
				log.Warn("forbidden", logger.Err(err))
				return
			case errors.Is(err, service.ErrCertificateNotFound):
				response.WriteError(c, http.StatusNotFound, "certificate not found")
				log.Warn("certificate not found", logger.Err(err))
				return
			case errors.Is(err, service.ErrInvalidStatusTransition):
				response.WriteError(c, http.StatusConflict, "invalid certificate status transition")
				log.Warn("invalid status transition", logger.Err(err))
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

		c.JSON(http.StatusOK, toCertificateResponse(cert))
	}
}

// RevokeCertificate godoc
// @Summary      Revoke certificate (ADMIN)
// @Description  Revokes a verified certificate (verified -> revoked).
// @Tags         Verification
// @Security     basicAuth
// @Accept       json
// @Produce      json
// @Param        id       path      string                   true  "Certificate ID (UUID)"
// @Param        request  body      RevokeCertificateRequest true  "Revocation reason"
// @Success      200  {object}  CertificateResponse
// @Failure      400  {object}  response.ErrorResponse
// @Failure      403  {object}  response.ErrorResponse
// @Failure      404  {object}  response.ErrorResponse
// @Failure      409  {object}  response.ErrorResponse
// @Failure      422  {object}  response.ValidationErrorResponse
// @Failure      500  {object}  response.ErrorResponse
// @Router       /certificates/{id}/revoke [post]
func (h *Handler) RevokeCertificate() gin.HandlerFunc {
	return func(c *gin.Context) {
		const op = "handler.certificate.RevokeCertificate"

		log := h.log.With(
			logger.Field{Key: "op", Value: op},
			logger.Field{Key: "request_id", Value: middleware.GetRequestID(c)},
		)

		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			response.WriteError(c, http.StatusBadRequest, "invalid certificate id")
			log.Warn("invalid certificate id", logger.Err(err))
			return
		}

		var req RevokeCertificateRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.WriteBindError(c, err)
			log.Warn("invalid request body", logger.Err(err))
			return
		}

		cert, err := h.certificateService.RevokeCertificate(c.Request.Context(), id, req.Reason)
		if err != nil {
			var ve service.ValidationError
			switch {
			case errors.Is(err, service.ErrForbidden):
				response.WriteError(c, http.StatusForbidden, "forbidden")
				log.Warn("forbidden", logger.Err(err))
				return
			case errors.Is(err, service.ErrCertificateNotFound):
				response.WriteError(c, http.StatusNotFound, "certificate not found")
				log.Warn("certificate not found", logger.Err(err))
				return
			case errors.Is(err, service.ErrInvalidStatusTransition):
				response.WriteError(c, http.StatusConflict, "invalid certificate status transition")
				log.Warn("invalid status transition", logger.Err(err))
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

		c.JSON(http.StatusOK, toCertificateResponse(cert))
	}
}
