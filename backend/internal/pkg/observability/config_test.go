package observability

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConfigFromEnv_DefaultsToDisabledNoop(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SERVICE_NAME", "")
	t.Setenv("OTEL_SERVICE_NAMESPACE", "")
	t.Setenv("OTEL_ENVIRONMENT_NAME", "")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
	t.Setenv("OTEL_PROPAGATORS", "")

	cfg := ConfigFromEnv("fallback-service", "test")

	require.False(t, cfg.Enabled)
	require.Equal(t, "fallback-service", cfg.ServiceName)
	require.Equal(t, "animal-ai", cfg.ServiceNamespace)
	require.Equal(t, "test", cfg.Environment)
	require.Equal(t, "grpc", cfg.Protocol)
	require.Equal(t, "tracecontext", cfg.Propagators)
}

func TestConfigFromEnv_ReadsExplicitOtelValues(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://signoz-otel-collector.signoz.svc.cluster.local:4317")
	t.Setenv("OTEL_SERVICE_NAME", "sub2api-prod")
	t.Setenv("OTEL_SERVICE_NAMESPACE", "animal-ai-prod")
	t.Setenv("OTEL_ENVIRONMENT_NAME", "production")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "grpc")
	t.Setenv("OTEL_PROPAGATORS", "tracecontext,baggage")

	cfg := ConfigFromEnv("fallback-service", "test")

	require.True(t, cfg.Enabled)
	require.Equal(t, "http://signoz-otel-collector.signoz.svc.cluster.local:4317", cfg.Endpoint)
	require.Equal(t, "sub2api-prod", cfg.ServiceName)
	require.Equal(t, "animal-ai-prod", cfg.ServiceNamespace)
	require.Equal(t, "production", cfg.Environment)
	require.Equal(t, "grpc", cfg.Protocol)
	require.Equal(t, "tracecontext,baggage", cfg.Propagators)
}
