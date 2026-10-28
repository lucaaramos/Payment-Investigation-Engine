package observability

import (
	"context"
	"net/http"
)

type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
	With(args ...any) Logger
}

type Metrics interface {
	IncInvestigationsTotal(diagnosis string)
	ObserveInvestigationDuration(seconds float64)
	IncSourceQueryTotal(source, status string)
	ObserveSourceQueryDuration(source string, seconds float64)
	IncSourceErrorsTotal(source, code string)
	Handler() http.Handler
}

type CorrelationIDKey string

const CorrelationKey CorrelationIDKey = "correlation_id"

func GetCorrelationID(ctx context.Context) string {
	if v := ctx.Value(CorrelationKey); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func WithCorrelationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, CorrelationKey, id)
}
