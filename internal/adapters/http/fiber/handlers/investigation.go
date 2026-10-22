package handlers

import (
	"errors"
	"log/slog"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/application/investigation"
	domainInvestigation "github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/observability"
)

type InvestigationHandler struct {
	executeUC *investigation.ExecuteInvestigationUseCase
	queryUC   *investigation.QueryInvestigationUseCase
	listUC    *investigation.ListInvestigationsUseCase
	logger    *slog.Logger
}

func NewInvestigationHandler(
	executeUC *investigation.ExecuteInvestigationUseCase,
	queryUC *investigation.QueryInvestigationUseCase,
	listUC *investigation.ListInvestigationsUseCase,
	logger *slog.Logger,
) *InvestigationHandler {
	return &InvestigationHandler{
		executeUC: executeUC,
		queryUC:   queryUC,
		listUC:    listUC,
		logger:    logger,
	}
}

func (h *InvestigationHandler) Execute(c fiber.Ctx) error {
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

	correlationID := observability.GetCorrelationID(ctx)
	if correlationID == "" {
		correlationID = "unknown"
	}

	result, err := h.executeUC.Execute(ctx, investigation.ExecuteInvestigationCommand{
		TransferID:    transferID,
		CorrelationID: correlationID,
	})
	if err != nil {
		if errors.Is(err, investigation.ErrTransferNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": fiber.Map{
					"code":    "TRANSFER_NOT_FOUND",
					"message": "Transfer not found",
				},
			})
		}
		if errors.Is(err, investigation.ErrNoSourcesConfigured) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"error": fiber.Map{
					"code":    "NO_SOURCES_CONFIGURED",
					"message": "No sources configured for investigation",
				},
			})
		}
		h.logger.Error("execute investigation failed", "error", err, "correlation_id", correlationID)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fiber.Map{
				"code":    "INTERNAL_ERROR",
				"message": "Failed to execute investigation",
			},
		})
	}

	return c.Status(fiber.StatusCreated).JSON(toInvestigationResponse(result.Investigation))
}

func (h *InvestigationHandler) GetInvestigation(c fiber.Ctx) error {
	ctx := c.Context()

	investigationIDStr := c.Params("investigationID")
	investigationID, err := shared.ParseInvestigationID(investigationIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fiber.Map{
				"code":    "INVALID_INVESTIGATION_ID",
				"message": "Invalid investigation ID format",
			},
		})
	}

	result, err := h.queryUC.Execute(ctx, investigation.QueryInvestigationCommand{InvestigationID: investigationID})
	if err != nil {
		if errors.Is(err, investigation.ErrInvestigationNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": fiber.Map{
					"code":    "INVESTIGATION_NOT_FOUND",
					"message": "Investigation not found",
				},
			})
		}
		correlationID := observability.GetCorrelationID(ctx)
		h.logger.Error("query investigation failed", "error", err, "correlation_id", correlationID)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fiber.Map{
				"code":    "INTERNAL_ERROR",
				"message": "Failed to query investigation",
			},
		})
	}

	return c.JSON(toInvestigationDetailResponse(&result))
}

func (h *InvestigationHandler) ListInvestigations(c fiber.Ctx) error {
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

	limit := 20
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	offset := 0
	if o := c.Query("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	result, err := h.listUC.Execute(ctx, investigation.ListInvestigationsCommand{
		TransferID: transferID,
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		correlationID := observability.GetCorrelationID(ctx)
		h.logger.Error("list investigations failed", "error", err, "correlation_id", correlationID)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fiber.Map{
				"code":    "INTERNAL_ERROR",
				"message": "Failed to list investigations",
			},
		})
	}

	investigations := make([]fiber.Map, len(result.Investigations))
	for i, inv := range result.Investigations {
		investigations[i] = toInvestigationSummaryResponse(inv)
	}

	return c.JSON(fiber.Map{
		"investigations": investigations,
		"total":          result.Total,
		"limit":          limit,
		"offset":         offset,
	})
}

func toInvestigationResponse(inv *domainInvestigation.Investigation) fiber.Map {
	completedAt := ""
	if inv.CompletedAt != nil {
		completedAt = inv.CompletedAt.Format("2006-01-02T15:04:05Z07:00")
	}

	diagCode := ""
	if inv.DiagnosisCode != nil {
		diagCode = inv.DiagnosisCode.String()
	}

	sourcesQueried := make([]string, len(inv.SourcesQueried))
	for i, s := range inv.SourcesQueried {
		sourcesQueried[i] = s.String()
	}

	return fiber.Map{
		"id":                inv.ID.String(),
		"transfer_id":       inv.TransferID.String(),
		"execution_status":  inv.ExecutionStatus,
		"diagnosis_code":    diagCode,
		"diagnosis_summary": inv.DiagnosisSummary,
		"rules_version":     inv.RulesVersion,
		"started_at":        inv.StartedAt.Format("2006-01-02T15:04:05Z07:00"),
		"completed_at":      completedAt,
		"sources_queried":   sourcesQueried,
		"evidence":          toEvidenceResponse(inv.Evidence),
		"limitations":       toLimitationsResponse(inv.Limitations),
		"correlation_id":    inv.CorrelationID,
	}
}

func toInvestigationSummaryResponse(inv *domainInvestigation.Investigation) fiber.Map {
	completedAt := ""
	if inv.CompletedAt != nil {
		completedAt = inv.CompletedAt.Format("2006-01-02T15:04:05Z07:00")
	}

	diagCode := ""
	if inv.DiagnosisCode != nil {
		diagCode = inv.DiagnosisCode.String()
	}

	return fiber.Map{
		"id":                inv.ID.String(),
		"execution_status":  inv.ExecutionStatus,
		"diagnosis_code":    diagCode,
		"diagnosis_summary": inv.DiagnosisSummary,
		"started_at":        inv.StartedAt.Format("2006-01-02T15:04:05Z07:00"),
		"completed_at":      completedAt,
	}
}

func toInvestigationDetailResponse(result *investigation.QueryInvestigationResult) fiber.Map {
	resp := toInvestigationResponse(result.Investigation)
	resp["source_results"] = toSourceResultsResponse(result.SourceResults)
	resp["events"] = toEventsResponse(result.Events)
	return resp
}

func toSourceResultsResponse(results []*domainInvestigation.SourceResult) []fiber.Map {
	resp := make([]fiber.Map, len(results))
	for i, r := range results {
		normStatus := ""
		if r.NormalizedStatus != nil {
			normStatus = r.NormalizedStatus.String()
		}

		amount := ""
		if r.Amount != nil {
			amount = r.Amount.MajorUnits()
		}

		currency := ""
		if r.Currency != nil {
			currency = r.Currency.String()
		}

		eventAt := ""
		if r.EventAt != nil {
			eventAt = r.EventAt.Format("2006-01-02T15:04:05Z07:00")
		}

		resp[i] = fiber.Map{
			"id":                 r.ID.String(),
			"source_name":        r.SourceName.String(),
			"query_status":       r.QueryStatus,
			"normalized_status":  normStatus,
			"source_reference":   r.SourceReference,
			"external_id":        r.ExternalID,
			"amount":             amount,
			"currency":           currency,
			"event_at":           eventAt,
			"queried_at":         r.QueriedAt.Format("2006-01-02T15:04:05Z07:00"),
			"error_code":         r.ErrorCode,
			"error_message_safe": r.ErrorMessageSafe,
			"raw_response_hash":  r.RawResponseHash,
		}
	}
	return resp
}

func toEventsResponse(events []*domainInvestigation.InvestigationEvent) []fiber.Map {
	resp := make([]fiber.Map, len(events))
	for i, e := range events {
		resp[i] = fiber.Map{
			"id":             e.ID.String(),
			"event_type":     e.EventType,
			"occurred_at":    e.OccurredAt.Format("2006-01-02T15:04:05Z07:00"),
			"details":        e.Details,
			"correlation_id": e.CorrelationID,
		}
	}
	return resp
}

func toEvidenceResponse(evidence []domainInvestigation.Evidence) []fiber.Map {
	resp := make([]fiber.Map, len(evidence))
	for i, e := range evidence {
		normStatus := ""
		if e.NormalizedStatus != nil {
			normStatus = e.NormalizedStatus.String()
		}
		resp[i] = fiber.Map{
			"source_name":       e.SourceName.String(),
			"query_status":      e.QueryStatus,
			"normalized_status": normStatus,
			"key_finding":       e.KeyFinding,
		}
	}
	return resp
}

func toLimitationsResponse(limitations []domainInvestigation.Limitation) []string {
	resp := make([]string, len(limitations))
	for i, l := range limitations {
		resp[i] = string(l)
	}
	return resp
}
