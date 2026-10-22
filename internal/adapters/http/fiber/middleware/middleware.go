package middleware

import (
	"errors"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/observability"
)

func CorrelationID() fiber.Handler {
	return func(c fiber.Ctx) error {
		cid := c.Get("X-Correlation-ID")
		if cid == "" {
			cid = uuid.NewString()
		}
		c.Set("X-Correlation-ID", cid)
		ctx := observability.WithCorrelationID(c.Context(), cid)
		c.SetContext(ctx)
		return c.Next()
	}
}

func RequestID() fiber.Handler {
	return func(c fiber.Ctx) error {
		rid := c.Get("X-Request-ID")
		if rid == "" {
			rid = uuid.NewString()
		}
		c.Set("X-Request-ID", rid)
		return c.Next()
	}
}

func StructuredLogging(logger *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		latency := time.Since(start)

		correlationID := observability.GetCorrelationID(c.Context())

		attrs := []any{
			"method", c.Method(),
			"path", c.Path(),
			"status", c.Response().StatusCode(),
			"latency_ms", latency.Milliseconds(),
			"correlation_id", correlationID,
			"request_id", c.Get("X-Request-ID"),
		}

		if err != nil {
			attrs = append(attrs, "error", err.Error())
			logger.Error("http_request", attrs...)
		} else {
			logger.Info("http_request", attrs...)
		}

		return err
	}
}

func ErrorHandler(logger *slog.Logger) fiber.ErrorHandler {
	return func(c fiber.Ctx, err error) error {
		code := fiber.StatusInternalServerError
		errCode := "INTERNAL_ERROR"
		message := "Internal server error"

		var fiberErr *fiber.Error
		if errors.As(err, &fiberErr) {
			code = fiberErr.Code
			errCode = "HTTP_ERROR"
			message = fiberErr.Message
		}

		correlationID := observability.GetCorrelationID(c.Context())

		logger.Error("http_error",
			"status", code,
			"error_code", errCode,
			"message", message,
			"path", c.Path(),
			"method", c.Method(),
			"correlation_id", correlationID,
		)

		return c.Status(code).JSON(fiber.Map{
			"error": fiber.Map{
				"code":    errCode,
				"message": message,
			},
		})
	}
}
