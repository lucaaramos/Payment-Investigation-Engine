package fiber

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/http/fiber/handlers"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/http/fiber/middleware"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/application/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/application/transfer"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/platform/config"
)

type Server struct {
	app        *fiber.App
	config     *config.Config
	logger     *slog.Logger
	shutdownCh chan os.Signal
}

func NewServer(
	cfg *config.Config,
	logger *slog.Logger,
	readinessChecker handlers.ReadinessChecker,
	queryTransferUC *transfer.QueryTransferUseCase,
	executeInvestigationUC *investigation.ExecuteInvestigationUseCase,
	queryInvestigationUC *investigation.QueryInvestigationUseCase,
	listInvestigationsUC *investigation.ListInvestigationsUseCase,
) *Server {
	app := fiber.New(fiber.Config{
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
		IdleTimeout:  cfg.HTTP.IdleTimeout,
		BodyLimit:    cfg.HTTP.BodyLimit,
		ErrorHandler: middleware.ErrorHandler(logger),
	})

	server := &Server{
		app:        app,
		config:     cfg,
		logger:     logger,
		shutdownCh: make(chan os.Signal, 1),
	}

	server.setupMiddleware()
	server.setupRoutes(readinessChecker, queryTransferUC, executeInvestigationUC, queryInvestigationUC, listInvestigationsUC)

	return server
}

func (s *Server) setupMiddleware() {
	s.app.Use(recover.New())
	s.app.Use(middleware.CorrelationID())
	s.app.Use(middleware.StructuredLogging(s.logger))
	s.app.Use(middleware.RequestID())
}

func (s *Server) setupRoutes(
	readinessChecker handlers.ReadinessChecker,
	queryTransferUC *transfer.QueryTransferUseCase,
	executeInvestigationUC *investigation.ExecuteInvestigationUseCase,
	queryInvestigationUC *investigation.QueryInvestigationUseCase,
	listInvestigationsUC *investigation.ListInvestigationsUseCase,
) {
	healthHandler := handlers.NewHealthHandler(readinessChecker)
	transferHandler := handlers.NewTransferHandler(queryTransferUC, s.logger)
	investigationHandler := handlers.NewInvestigationHandler(executeInvestigationUC, queryInvestigationUC, listInvestigationsUC, s.logger)

	// Health endpoints (no auth)
	s.app.Get("/healthz", healthHandler.Healthz)
	s.app.Get("/readyz", healthHandler.Readyz)

	// API v1
	api := s.app.Group("/api/v1", middleware.APIKeyAuth(s.config.HTTP.EnableAuth, s.config.HTTP.APIKey))

	// Transfer routes
	api.Get("/transfers/:transferID", transferHandler.GetTransfer)
	api.Post("/transfers/:transferID/investigations", investigationHandler.Execute)

	// Investigation routes
	api.Get("/investigations/:investigationID", investigationHandler.GetInvestigation)
	api.Get("/transfers/:transferID/investigations", investigationHandler.ListInvestigations)
}

func (s *Server) Start() error {
	addr := s.config.HTTP.Host + ":" + strconv.Itoa(s.config.HTTP.Port)
	s.logger.Info("starting HTTP server", "addr", addr)
	return s.app.Listen(addr)
}

func (s *Server) StartWithGracefulShutdown() error {
	signal.Notify(s.shutdownCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-s.shutdownCh
		s.logger.Info("shutdown signal received, gracefully stopping server")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.app.ShutdownWithContext(ctx); err != nil {
			s.logger.Error("server shutdown error", "error", err)
		}
	}()

	return s.Start()
}

func (s *Server) App() *fiber.App {
	return s.app
}
