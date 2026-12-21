package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leyl1ne/CertificateService/internal/transport/http/response"
	"github.com/leyl1ne/CertificateService/pkg/httpserver"
	"github.com/leyl1ne/CertificateService/pkg/logger"
)

func ServiceBasicAuthMiddleware(log logger.Logger, basicAuth httpserver.BasicAuth) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !basicAuth.Enabled {
			c.Next()
			return
		}

		user, pass, ok := c.Request.BasicAuth()
		if !ok || user != basicAuth.Username || pass != basicAuth.Password {
			c.Header("WWW-Authenticate", `Basic realm="CertificateService"`)
			response.WriteErrorAbort(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		c.Next()
	}
}
