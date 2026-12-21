package server

import (
	"google.golang.org/grpc"

	certificatev1 "github.com/leyl1ne/CertificateService/api/proto/certificate/v1"
	grpchandler "github.com/leyl1ne/CertificateService/internal/transport/grpc/handler"
	"github.com/leyl1ne/CertificateService/internal/transport/grpc/interceptor"
	"github.com/leyl1ne/CertificateService/pkg/logger"
)

// NewServer builds the CertificateService gRPC server with recovery and logging interceptors.
// Recovery is the outermost interceptor so that panics in logging and handlers are both caught.
func NewServer(log logger.Logger, certificateHandler *grpchandler.Handler) *grpc.Server {
	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptor.RecoveryInterceptor(log),
			interceptor.LoggerInterceptor(log),
		),
	)

	certificatev1.RegisterCertificateServiceServer(grpcServer, certificateHandler)

	return grpcServer
}
