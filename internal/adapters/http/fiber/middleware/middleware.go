package middleware

import (
	"crypto/subtle"
	"log/slog"
	"strings"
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

func APIKeyAuth(enabled bool, apiKey string) fiber.Handler {
	return func(c fiber.Ctx) error {
		if !enabled {
			return c.Next()
		}

		provided := strings.TrimSpace(c.Get("X-API-Key"))
		if provided == "" {
			authHeader := strings.TrimSpace(c.Get("Authorization"))
			if len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
				provided = strings.TrimSpace(authHeader[7:])
			}
		}

		if apiKey == "" || provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(apiKey)) != 1 {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": fiber.Map{
					"code":    "UNAUTHORIZED",
					"message": "Invalid or missing API key",
				},
			})
		}

		return c.Next()
	}
}

func ErrorHandler(logger *slog.Logger) fiber.ErrorHandler {
	return func(c fiber.Ctx, err error) error {
		code := fiber.StatusInternalServerError
		errCode := "INTERNAL_ERROR"
		message := "Internal server error"

		if e, ok := err.(*fiber.Error); ok {
			code = e.Code
			errCode = "HTTP_ERROR"
			message = e.Message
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
