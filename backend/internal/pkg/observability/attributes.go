package observability

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

func httpStatusAttribute(status int) attribute.KeyValue {
	return attribute.Int("http.status_code", status)
}

type ProviderCallAttributes struct {
	Provider            string
	Model               string
	Operation           string
	InputTokens         int
	OutputTokens        int
	FirstTokenLatencyMS int
	TotalLatencyMS      int
	RetryCount          int
	FallbackProvider    string
}

func ProviderAttributes(values ProviderCallAttributes) []attribute.KeyValue {
	attrs := []attribute.KeyValue{
		attribute.String("llm.provider", values.Provider),
		attribute.String("llm.model", values.Model),
		attribute.String("llm.operation", values.Operation),
		attribute.Int("llm.input_tokens", values.InputTokens),
		attribute.Int("llm.output_tokens", values.OutputTokens),
		attribute.Int("llm.first_token_latency_ms", values.FirstTokenLatencyMS),
		attribute.Int("llm.total_latency_ms", values.TotalLatencyMS),
		attribute.Int("llm.retry_count", values.RetryCount),
	}
	if values.FallbackProvider != "" {
		attrs = append(attrs, attribute.String("llm.fallback_provider", values.FallbackProvider))
	}
	return attrs
}

func AddStreamStart(ctx context.Context) {
	trace.SpanFromContext(ctx).AddEvent("stream.start")
}

func AddStreamFirstToken(ctx context.Context) {
	trace.SpanFromContext(ctx).AddEvent("stream.first_token")
}

func AddStreamEnd(ctx context.Context) {
	trace.SpanFromContext(ctx).AddEvent("stream.end")
}

func AddStreamClientDisconnect(ctx context.Context) {
	trace.SpanFromContext(ctx).AddEvent("stream.client_disconnect")
}

func AddStreamUpstreamError(ctx context.Context, message string) {
	trace.SpanFromContext(ctx).AddEvent("stream.upstream_error", trace.WithAttributes(attribute.String("error.message", message)))
}
