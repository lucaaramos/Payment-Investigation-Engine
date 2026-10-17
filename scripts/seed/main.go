package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/persistence/postgres"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/money"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/transfer"
)

func main() {
	logger := slog.Default()

	dsn := getEnv("DB_DSN", "postgres://postgres:postgres@localhost:5432/payment_investigation?sslmode=disable")

	ctx := context.Background()

	db, err := postgres.NewDB(ctx, dsn, 10)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	repo := postgres.NewTransferRepo(db.Pool())

	transfers := []*transfer.Transfer{
		{
			ID:             shared.NewTransferID(),
			ExternalRef:    "TXN-2024-001",
			Amount:         money.Money(150000), // 1500.00
			Currency:       money.CurrencyARS,
			InternalStatus: transfer.InternalStatusConfirmed,
			CreatedAt:      time.Now().Add(-24 * time.Hour),
			UpdatedAt:      time.Now().Add(-24 * time.Hour),
			KnownExternalRefs: []transfer.ExternalReference{
				{SourceName: shared.SourceProviderA, SourceRef: "TXN-2024-001_prov_a", ExternalID: "prov_a_TXN-2024-001", CreatedAt: time.Now().Add(-24 * time.Hour)},
				{SourceName: shared.SourceProviderB, SourceRef: "TXN-2024-001_prov_b", ExternalID: "prov_b_TXN-2024-001", CreatedAt: time.Now().Add(-24 * time.Hour)},
			},
		},
		{
			ID:             shared.NewTransferID(),
			ExternalRef:    "TXN-2024-002",
			Amount:         money.Money(250000), // 2500.00
			Currency:       money.CurrencyUSD,
			InternalStatus: transfer.InternalStatusPending,
			CreatedAt:      time.Now().Add(-12 * time.Hour),
			UpdatedAt:      time.Now().Add(-12 * time.Hour),
			KnownExternalRefs: []transfer.ExternalReference{
				{SourceName: shared.SourceProviderA, SourceRef: "TXN-2024-002_prov_a", ExternalID: "prov_a_TXN-2024-002", CreatedAt: time.Now().Add(-12 * time.Hour)},
			},
		},
		{
			ID:             shared.NewTransferID(),
			ExternalRef:    "TXN-2024-003",
			Amount:         money.Money(75000), // 750.00
			Currency:       money.CurrencyEUR,
			InternalStatus: transfer.InternalStatusRejected,
			CreatedAt:      time.Now().Add(-6 * time.Hour),
			UpdatedAt:      time.Now().Add(-6 * time.Hour),
			KnownExternalRefs: []transfer.ExternalReference{
				{SourceName: shared.SourceProviderB, SourceRef: "TXN-2024-003_prov_b", ExternalID: "prov_b_TXN-2024-003", CreatedAt: time.Now().Add(-6 * time.Hour)},
			},
		},
		{
			ID:             shared.NewTransferID(),
			ExternalRef:    "TXN-2024-004",
			Amount:         money.Money(500000), // 5000.00
			Currency:       money.CurrencyARS,
			InternalStatus: transfer.InternalStatusCreated,
			CreatedAt:      time.Now().Add(-1 * time.Hour),
			UpdatedAt:      time.Now().Add(-1 * time.Hour),
		},
		{
			ID:             shared.NewTransferID(),
			ExternalRef:    "TXN-2024-005",
			Amount:         money.Money(1000000), // 10000.00
			Currency:       money.CurrencyBRL,
			InternalStatus: transfer.InternalStatusConfirmed,
			CreatedAt:      time.Now().Add(-48 * time.Hour),
			UpdatedAt:      time.Now().Add(-48 * time.Hour),
			KnownExternalRefs: []transfer.ExternalReference{
				{SourceName: shared.SourceProviderA, SourceRef: "TXN-2024-005_prov_a", ExternalID: "prov_a_TXN-2024-005", CreatedAt: time.Now().Add(-48 * time.Hour)},
				{SourceName: shared.SourceProviderB, SourceRef: "TXN-2024-005_prov_b", ExternalID: "prov_b_TXN-2024-005", CreatedAt: time.Now().Add(-48 * time.Hour)},
			},
		},
	}

	for _, t := range transfers {
		if err := repo.Save(ctx, t); err != nil {
			logger.Error("failed to save transfer", "external_ref", t.ExternalRef, "error", err)
		} else {
			logger.Info("seeded transfer", "external_ref", t.ExternalRef, "id", t.ID.String())
		}
	}

	logger.Info("seeding completed")
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
