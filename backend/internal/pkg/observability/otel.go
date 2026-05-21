package observability

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.34.0"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "sub2api"

func Init(ctx context.Context, cfg Config) (func(context.Context) error, error) {
	SetTextMapPropagator(cfg.Propagators)
	if !cfg.Enabled {
		return func(context.Context) error { return nil }, nil
	}
	if strings.ToLower(cfg.Protocol) != "grpc" {
		return nil, fmt.Errorf("unsupported otel protocol %q", cfg.Protocol)
	}

	endpoint := grpcEndpoint(cfg.Endpoint)
	exporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint(endpoint),
		otlptracegrpc.WithInsecure(),
	)
	if err != nil {
		return nil, err
	}

	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceNameKey.String(cfg.ServiceName),
			semconv.ServiceNamespaceKey.String(cfg.ServiceNamespace),
			semconv.DeploymentEnvironmentName(cfg.Environment),
		),
	)
	if err != nil {
		return nil, err
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}

func grpcEndpoint(rawEndpoint string) string {
	parsed, err := url.Parse(rawEndpoint)
	if err != nil || parsed.Host == "" {
		return strings.TrimPrefix(rawEndpoint, "http://")
	}
	return parsed.Host
}

func Tracer() trace.Tracer {
	return otel.Tracer(tracerName)
}
