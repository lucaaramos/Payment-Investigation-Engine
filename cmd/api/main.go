package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/http/fiber"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/persistence/postgres"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources/internalsource"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources/provider_a"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources/provider_b"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/application/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/application/transfer"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/platform/config"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/platform/observability"
)

const rulesVersion = "v1.0.0"

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := observability.NewLogger(cfg.App.LogLevel)
	slog.SetDefault(logger)

	db, err := postgres.NewDB(context.Background(), cfg.DSN(), cfg.Database.MaxConns)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	logger.Info("database connected")

	transferRepo := postgres.NewTransferRepo(db.Pool())
	investigationRepo := postgres.NewInvestigationRepo(db.Pool())

	sourceRegistry := sources.NewRegistry(
		transferRepo,
		internalsource.AdapterConfig{Timeout: cfg.Sources.Internal.Timeout, Enabled: cfg.Sources.Internal.Enabled},
		provider_a.AdapterConfig{Timeout: cfg.Sources.ProviderA.Timeout, Enabled: cfg.Sources.ProviderA.Enabled, BaseURL: cfg.Sources.ProviderA.BaseURL},
		provider_b.AdapterConfig{Timeout: cfg.Sources.ProviderB.Timeout, Enabled: cfg.Sources.ProviderB.Enabled, BaseURL: cfg.Sources.ProviderB.BaseURL},
	)

	queryTransferUC := transfer.NewQueryTransferUseCase(transferRepo)
	executeInvestigationUC := investigation.NewExecuteInvestigationUseCase(
		transferRepo,
		investigationRepo,
		sourceRegistry,
		rulesVersion,
		3, // max concurrency
		10*time.Second,
	)
	queryInvestigationUC := investigation.NewQueryInvestigationUseCase(investigationRepo)
	listInvestigationsUC := investigation.NewListInvestigationsUseCase(investigationRepo)

	server := fiber.NewServer(
		cfg,
		logger,
		queryTransferUC,
		executeInvestigationUC,
		queryInvestigationUC,
		listInvestigationsUC,
	)

	if err := server.StartWithGracefulShutdown(); err != nil {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}
