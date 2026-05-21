package logger

import (
	"context"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

func TraceFieldsFromContext(ctx context.Context) []zap.Field {
	spanCtx := trace.SpanContextFromContext(ctx)
	if !spanCtx.IsValid() {
		return nil
	}
	return []zap.Field{
		zap.String("trace_id", spanCtx.TraceID().String()),
		zap.String("span_id", spanCtx.SpanID().String()),
	}
}

func WithTrace(ctx context.Context, fields ...zap.Field) []zap.Field {
	traceFields := TraceFieldsFromContext(ctx)
	if len(traceFields) == 0 {
		return fields
	}
	result := make([]zap.Field, 0, len(traceFields)+len(fields))
	result = append(result, traceFields...)
	result = append(result, fields...)
	return result
}
