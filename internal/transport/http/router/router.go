package router

import (
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	certificatehandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificate"
	certificatetypehandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificatetype"
	docshandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/docs"
	healthhandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/health"
	"github.com/leyl1ne/CertificateService/internal/transport/http/middleware"
	"github.com/leyl1ne/CertificateService/pkg/httpserver"
	"github.com/leyl1ne/CertificateService/pkg/logger"
)

func init() {
	// Validation errors are reported with the wire name of the field (json/form tag),
	// e.g. "certificate_type" instead of the Go field name "CertificateType".
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		v.RegisterTagNameFunc(func(fld reflect.StructField) string {
			for _, tag := range []string{"json", "form"} {
				name := strings.SplitN(fld.Tag.Get(tag), ",", 2)[0]
				if name != "" && name != "-" {
					return name
				}
			}
			return fld.Name
		})
	}
}

// Deps holds all collaborators required to build the HTTP router.
// Wire it up at composition root (cmd/.../main.go) and pass to New.
type Handlers struct {
	CertificateHandler     *certificatehandler.Handler
	CertificateTypeHandler *certificatetypehandler.Handler
	DocsHandler            *docshandler.DocsHandler
	HealthHandler          *healthhandler.HealthHandler
}

func SetupRouter(
	log logger.Logger,
	handlers Handlers,
	cfg httpserver.Config,
) *gin.Engine {
	router := gin.New()

	router.Use(
		gin.Recovery(),
		middleware.LoggerMiddleware(log),
		middleware.ServiceBasicAuthMiddleware(log, cfg.HTTP.BasicAuth),
	)

	// Health check
	router.GET("/health", handlers.HealthHandler.Health())

	// Documentation for api
	router.GET("/docs", handlers.DocsHandler.Redirect())
	router.GET("/swagger", handlers.DocsHandler.UI())
	router.GET("/swagger/api.yaml", handlers.DocsHandler.Spec())

	authorized := router.Group("")
	authorized.Use(middleware.ExtractHeadersMiddleware(log))
	{
		// ---- Certificates -------------------------------------------------------
		// Static route /certificates/expiring must be registered before the
		// parametrised /certificates/:id — gin gives it priority over :id.
		authorized.GET("/certificates", handlers.CertificateHandler.ListCertificates())
		authorized.POST("/certificates", handlers.CertificateHandler.UploadCertificate())
		authorized.GET("/certificates/expiring", handlers.CertificateHandler.ListExpiringCertificates())

		authorized.GET("/certificates/:id", handlers.CertificateHandler.GetCertificate())
		authorized.PATCH("/certificates/:id", handlers.CertificateHandler.UpdateCertificate())
		authorized.DELETE("/certificates/:id", handlers.CertificateHandler.DeleteCertificate())

		authorized.POST("/certificates/:id/products", handlers.CertificateHandler.LinkCertificateToProduct())
		authorized.POST("/certificates/:id/verify", handlers.CertificateHandler.VerifyCertificate())
		authorized.POST("/certificates/:id/revoke", handlers.CertificateHandler.RevokeCertificate())

		// ---- Admin: certificate types -------------------------------------------
		authorized.GET("/admin/certificate-types", handlers.CertificateTypeHandler.ListCertificateTypes())
		authorized.POST("/admin/certificate-types", handlers.CertificateTypeHandler.CreateCertificateType())
	}

	return router
}
