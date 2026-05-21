package observability

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

func TestInitConfiguresTraceContextPropagatorWithoutEndpoint(t *testing.T) {
	shutdown, err := Init(t.Context(), Config{
		Enabled:          false,
		ServiceName:      "sub2api",
		ServiceNamespace: "animal-ai",
		Environment:      "test",
		Protocol:         "grpc",
		Propagators:      "tracecontext",
	})

	require.NoError(t, err)
	require.NotNil(t, shutdown)
	t.Cleanup(func() { _ = shutdown(context.Background()) })
	require.IsType(t, propagation.TraceContext{}, otel.GetTextMapPropagator())
}

func TestInitWithEnabledExporterMergesResourceSchemas(t *testing.T) {
	shutdown, err := Init(t.Context(), Config{
		Enabled:          true,
		Endpoint:         "localhost:4317",
		ServiceName:      "sub2api",
		ServiceNamespace: "animal-ai",
		Environment:      "test",
		Protocol:         "grpc",
		Propagators:      "tracecontext",
	})

	require.NoError(t, err)
	require.NotNil(t, shutdown)
	t.Cleanup(func() { _ = shutdown(context.Background()) })
}
