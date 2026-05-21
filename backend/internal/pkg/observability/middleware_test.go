package observability

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func TestMiddlewareExtractsTraceparentIntoRequestContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	SetTextMapPropagator("tracecontext")

	router := gin.New()
	router.Use(Middleware("sub2api"))
	router.GET("/health", func(c *gin.Context) {
		spanCtx := trace.SpanContextFromContext(c.Request.Context())
		require.True(t, spanCtx.IsValid())
		require.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", spanCtx.TraceID().String())
		c.Status(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	require.Equal(t, http.StatusNoContent, rr.Code)
}

func TestNoopPropagatorDoesNotInjectTraceHeaders(t *testing.T) {
	carrier := propagation.MapCarrier{}
	NoopTextMapPropagator{}.Inject(t.Context(), carrier)

	require.Empty(t, carrier.Get("traceparent"))
	require.Empty(t, carrier.Get("tracestate"))
}
