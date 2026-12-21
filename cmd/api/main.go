package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/leyl1ne/CertificateService/internal/config/app"
	postgresInfra "github.com/leyl1ne/CertificateService/internal/infra/postgres"
	registryInfra "github.com/leyl1ne/CertificateService/internal/infra/registry"
	postgresRepo "github.com/leyl1ne/CertificateService/internal/repository/postgres"
	certificateservice "github.com/leyl1ne/CertificateService/internal/service/certificate"
	certificatetypeservice "github.com/leyl1ne/CertificateService/internal/service/certificatetype"
	grpchandler "github.com/leyl1ne/CertificateService/internal/transport/grpc/handler"
	grpcserver "github.com/leyl1ne/CertificateService/internal/transport/grpc/server"
	certificatehandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificate"
	certificatetypehandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/certificatetype"
	docshandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/docs"
	healthhandler "github.com/leyl1ne/CertificateService/internal/transport/http/handler/health"
	"github.com/leyl1ne/CertificateService/internal/transport/http/router"
	"github.com/leyl1ne/CertificateService/pkg/logger"
	"github.com/leyl1ne/CertificateService/pkg/logger/zl"
	"google.golang.org/grpc"
)

func main() {
	cfg, err := app.LoadConfig()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	zeroLog, err := zl.NewZerologLogger(cfg.Logger)
	if err != nil {
		log.Fatalf("failed to init zero logger: %v", err)
	}

	zeroLog.Info("http server started!", logger.Field{Key: "Addr", Value: cfg.Server.HTTP.Port})
	zeroLog.Info("grpc server started!", logger.Field{Key: "Addr", Value: cfg.Server.GRPC.Port})
	zeroLog.Debug("logger debug mode enabled")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	db, err := postgresInfra.Open(ctx, cfg.Postgres)
	if err != nil {
		zeroLog.Fatal("failed to connect database", logger.Field{Key: "error", Value: err.Error()})
		os.Exit(1)
	}

	repo := postgresRepo.NewPostgresRepository(db.Pool())
	registryClient := registryInfra.NewStubClient()

	certificateSvc := certificateservice.NewService(repo, registryClient)
	certificateTypeSvc := certificatetypeservice.NewService(repo)

	certificateH := certificatehandler.NewHandler(zeroLog, certificateSvc)
	certificateTypeH := certificatetypehandler.NewHandler(zeroLog, certificateTypeSvc)
	healthH := healthhandler.NewHealthHandler(cfg.App.Name, cfg.App.Version, cfg.App.Environment)
	docsH, err := docshandler.NewDocsHandler()
	if err != nil {
		zeroLog.Fatal("failed to create docs handler", logger.Err(err))
	}

	router := router.SetupRouter(
		zeroLog,
		router.Handlers{
			CertificateHandler:     certificateH,
			CertificateTypeHandler: certificateTypeH,
			HealthHandler:          healthH,
			DocsHandler:            docsH,
		},
		cfg.Server,
	)

	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.HTTP.Port),
		Handler:      router.Handler(),
		ReadTimeout:  cfg.Server.HTTP.ReadTimeout,
		WriteTimeout: cfg.Server.HTTP.WriteTimeout,
	}

	grpcListener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Server.GRPC.Port))
	if err != nil {
		zeroLog.Fatal("failed to listen grpc port", logger.Err(err))
	}

	grpcSrv := grpcserver.NewServer(zeroLog, grpchandler.NewHandler(zeroLog, certificateSvc))

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			zeroLog.Fatal("server failed", logger.Err(err))
		}
	}()

	go func() {
		if err := grpcSrv.Serve(grpcListener); err != nil {
			zeroLog.Fatal("grpc server failed", logger.Err(err))
		}
	}()

	<-ctx.Done()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.Server.GracefulShutdown)
	defer shutdownCancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		zeroLog.Error("failed to stop server gracefully", logger.Err(err))

		if err := httpServer.Close(); err != nil {
			zeroLog.Error("forced shutdown failed", logger.Err(err))
		}
	}

	stopGRPC(grpcSrv, cfg.Server.GracefulShutdown)

	zeroLog.Info("server exiting")

	if err := db.Close(); err != nil {
		zeroLog.Error("failed to close database client", logger.Field{Key: "error", Value: err.Error()})
	}
}

// stopGRPC drains in-flight RPCs and force-stops the server when the
// graceful drain exceeds the shutdown budget.
func stopGRPC(srv *grpc.Server, budget time.Duration) {
	done := make(chan struct{})
	go func() {
		srv.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(budget):
		srv.Stop()
	}
}
