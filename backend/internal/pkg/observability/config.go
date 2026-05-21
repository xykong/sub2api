package observability

import (
	"os"
	"strings"
)

const (
	defaultServiceNamespace = "animal-ai"
	defaultProtocol         = "grpc"
	defaultPropagators      = "tracecontext"
)

type Config struct {
	Enabled          bool
	Endpoint         string
	Protocol         string
	ServiceName      string
	ServiceNamespace string
	Environment      string
	Propagators      string
}

func ConfigFromEnv(defaultServiceName string, defaultEnvironment string) Config {
	endpoint := clean(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	serviceName := firstNonEmpty(os.Getenv("OTEL_SERVICE_NAME"), defaultServiceName, "sub2api")
	environment := firstNonEmpty(os.Getenv("OTEL_ENVIRONMENT_NAME"), os.Getenv("DEPLOYMENT_ENVIRONMENT"), defaultEnvironment, "production")
	serviceNamespace := firstNonEmpty(os.Getenv("OTEL_SERVICE_NAMESPACE"), defaultServiceNamespace)
	protocol := firstNonEmpty(os.Getenv("OTEL_EXPORTER_OTLP_PROTOCOL"), defaultProtocol)
	propagators := firstNonEmpty(os.Getenv("OTEL_PROPAGATORS"), defaultPropagators)

	return Config{
		Enabled:          endpoint != "",
		Endpoint:         endpoint,
		Protocol:         protocol,
		ServiceName:      serviceName,
		ServiceNamespace: serviceNamespace,
		Environment:      environment,
		Propagators:      propagators,
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if cleaned := clean(value); cleaned != "" {
			return cleaned
		}
	}
	return ""
}

func clean(value string) string {
	return strings.TrimSpace(value)
}
