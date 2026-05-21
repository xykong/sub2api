package observability

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestStreamEventHelpersDoNotPanicWithoutRecordingSpan(t *testing.T) {
	ctx, span := noop.NewTracerProvider().Tracer("test").Start(context.Background(), "stream")
	defer span.End()

	AddStreamStart(ctx)
	AddStreamFirstToken(ctx)
	AddStreamEnd(ctx)
	AddStreamClientDisconnect(ctx)
	AddStreamUpstreamError(ctx, "upstream unavailable")
}

func TestProviderAttributesUseLowCardinalityKeys(t *testing.T) {
	attrs := ProviderAttributes(ProviderCallAttributes{
		Provider:            "openai",
		Model:               "gpt-5.1",
		Operation:           "stream",
		InputTokens:         12,
		OutputTokens:        34,
		FirstTokenLatencyMS: 567,
		TotalLatencyMS:      890,
		RetryCount:          1,
		FallbackProvider:    "gemini",
	})

	keys := make([]string, 0, len(attrs))
	for _, attr := range attrs {
		keys = append(keys, string(attr.Key))
	}
	require.ElementsMatch(t, []string{
		"llm.provider",
		"llm.model",
		"llm.operation",
		"llm.input_tokens",
		"llm.output_tokens",
		"llm.first_token_latency_ms",
		"llm.total_latency_ms",
		"llm.retry_count",
		"llm.fallback_provider",
	}, keys)
}
