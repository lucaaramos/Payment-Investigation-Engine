package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
)

const defaultReadinessTimeout = 2 * time.Second

// ReadinessChecker verifies that critical downstream dependencies (e.g. PostgreSQL) are reachable.
type ReadinessChecker interface {
	HealthCheck(ctx context.Context) error
}

type HealthHandler struct {
	checker ReadinessChecker
	timeout time.Duration
}

func NewHealthHandler(checker ReadinessChecker) *HealthHandler {
	return &HealthHandler{
		checker: checker,
		timeout: defaultReadinessTimeout,
	}
}

func (h *HealthHandler) Healthz(c fiber.Ctx) error {
	return Healthz(c)
}

func (h *HealthHandler) Readyz(c fiber.Ctx) error {
	if h.checker != nil {
		ctx, cancel := context.WithTimeout(c.Context(), h.timeout)
		defer cancel()

		if err := h.checker.HealthCheck(ctx); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"status": "not_ready",
				"error":  "database unavailable",
			})
		}
	}

	return c.JSON(fiber.Map{"status": "ready"})
}

func Healthz(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok"})
}

func Readyz(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ready"})
}
