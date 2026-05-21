package logger

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

func TestTraceFieldsFromContext_ReturnsTraceAndSpanIDs(t *testing.T) {
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    mustTraceID(t, "4bf92f3577b34da6a3ce929d0e0e4736"),
		SpanID:     mustSpanID(t, "00f067aa0ba902b7"),
		TraceFlags: trace.FlagsSampled,
	}))

	fields := TraceFieldsFromContext(ctx)

	require.Len(t, fields, 2)
	require.Equal(t, zap.String("trace_id", "4bf92f3577b34da6a3ce929d0e0e4736"), fields[0])
	require.Equal(t, zap.String("span_id", "00f067aa0ba902b7"), fields[1])
}

func TestTraceFieldsFromContext_InvalidContextReturnsNil(t *testing.T) {
	require.Nil(t, TraceFieldsFromContext(context.Background()))
}

func mustTraceID(t *testing.T, value string) trace.TraceID {
	t.Helper()
	id, err := trace.TraceIDFromHex(value)
	require.NoError(t, err)
	return id
}

func mustSpanID(t *testing.T, value string) trace.SpanID {
	t.Helper()
	id, err := trace.SpanIDFromHex(value)
	require.NoError(t, err)
	return id
}
