package observability

import (
	"context"
	"strings"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func Middleware(serviceName string) gin.HandlerFunc {
	tracerName := clean(serviceName)
	if tracerName == "" {
		tracerName = "sub2api"
	}
	tracer := otel.Tracer(tracerName)

	return func(c *gin.Context) {
		if c.Request == nil {
			c.Next()
			return
		}

		ctx := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
		spanName := c.FullPath()
		if spanName == "" {
			spanName = c.Request.URL.Path
		}
		ctx, span := tracer.Start(ctx, spanName, trace.WithSpanKind(trace.SpanKindServer))
		defer span.End()

		c.Request = c.Request.WithContext(ctx)
		c.Next()
		span.SetAttributes(httpStatusAttribute(c.Writer.Status()))
	}
}

func SetTextMapPropagator(value string) {
	if strings.Contains(strings.ToLower(value), "baggage") {
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
			propagation.TraceContext{},
			propagation.Baggage{},
		))
		return
	}
	otel.SetTextMapPropagator(propagation.TraceContext{})
}

type NoopTextMapPropagator struct{}

func (NoopTextMapPropagator) Inject(context.Context, propagation.TextMapCarrier) {}

func (NoopTextMapPropagator) Extract(ctx context.Context, _ propagation.TextMapCarrier) context.Context {
	return ctx
}

func (NoopTextMapPropagator) Fields() []string { return nil }
