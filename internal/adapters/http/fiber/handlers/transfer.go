package handlers

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v3"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/application/transfer"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	domainTransfer "github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/transfer"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/observability"
)

type TransferHandler struct {
	queryUC *transfer.QueryTransferUseCase
	logger  *slog.Logger
}

func NewTransferHandler(queryUC *transfer.QueryTransferUseCase, logger *slog.Logger) *TransferHandler {
	return &TransferHandler{queryUC: queryUC, logger: logger}
}

func (h *TransferHandler) GetTransfer(c fiber.Ctx) error {
	ctx := c.Context()

	transferIDStr := c.Params("transferID")
	transferID, err := shared.ParseTransferID(transferIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fiber.Map{
				"code":    "INVALID_TRANSFER_ID",
				"message": "Invalid transfer ID format",
			},
		})
	}

	result, err := h.queryUC.Execute(ctx, transfer.QueryTransferCommand{TransferID: transferID})
	if err != nil {
		if errors.Is(err, transfer.ErrTransferNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": fiber.Map{
					"code":    "TRANSFER_NOT_FOUND",
					"message": "Transfer not found",
				},
			})
		}
		correlationID := observability.GetCorrelationID(ctx)
		h.logger.Error("query transfer failed", "error", err, "correlation_id", correlationID)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fiber.Map{
				"code":    "INTERNAL_ERROR",
				"message": "Failed to query transfer",
			},
		})
	}

	return c.JSON(toTransferResponse(result.Transfer))
}

func toTransferResponse(t *domainTransfer.Transfer) fiber.Map {
	return fiber.Map{
		"id":                  t.ID.String(),
		"external_ref":        t.ExternalRef,
		"amount":              t.Amount.MajorUnits(),
		"currency":            t.Currency.String(),
		"internal_status":     t.InternalStatus,
		"created_at":          t.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		"updated_at":          t.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		"known_external_refs": toExternalRefsResponse(t.KnownExternalRefs),
	}
}

func toExternalRefsResponse(refs []domainTransfer.ExternalReference) []fiber.Map {
	result := make([]fiber.Map, len(refs))
	for i, ref := range refs {
		result[i] = fiber.Map{
			"source_name": ref.SourceName.String(),
			"source_ref":  ref.SourceRef,
			"external_id": ref.ExternalID,
			"created_at":  ref.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
	}
	return result
}
