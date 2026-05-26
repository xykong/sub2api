//go:build unit

package handler

import (
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestNewGatewaySessionContextIncludesRealUserHeader(t *testing.T) {
	c, _ := testutil.NewGinTestContext(http.MethodPost, "/v1/chat/completions", `{"model":"claude-opus-4-6"}`)
	c.Request.Header.Set("User-Agent", "litellm-proxy")
	c.Request.Header.Set("X-Real-User-Id", "xiangyi.kong@happyelements.com")

	ctx := newGatewaySessionContext(c, 42)

	require.Equal(t, "litellm-proxy", ctx.UserAgent)
	require.Equal(t, int64(42), ctx.APIKeyID)
	require.Equal(t, "xiangyi.kong@happyelements.com", ctx.RealUserID)
}

func TestGatewaySessionContextRealUserStabilizesParsedChatCompletionsHash(t *testing.T) {
	svc := &service.GatewayService{}
	c, _ := testutil.NewGinTestContext(http.MethodPost, "/v1/chat/completions", "")
	c.Request.Header.Set("User-Agent", "litellm-proxy")
	c.Request.Header.Set("X-Real-User-Id", "xiangyi.kong@happyelements.com")
	sessionContext := newGatewaySessionContext(c, 42)

	parse := func(body string) *service.ParsedRequest {
		parsed, err := service.ParseGatewayRequest([]byte(body), "chat_completions")
		require.NoError(t, err)
		parsed.SessionContext = sessionContext
		return parsed
	}

	round1 := parse(`{
		"model":"claude-opus-4-6",
		"messages":[{"role":"user","content":"review this repository"}]
	}`)
	round2 := parse(`{
		"model":"claude-opus-4-6",
		"messages":[
			{"role":"user","content":"review this repository"},
			{"role":"assistant","content":"I found the gateway handlers."},
			{"role":"user","content":"continue with a focused fix"}
		]
	}`)

	h1 := svc.GenerateSessionHash(round1)
	h2 := svc.GenerateSessionHash(round2)

	require.NotEmpty(t, h1)
	require.Equal(t, h1, h2, "handler-derived real user context should stabilize growing OpenAI-compatible Claude conversations")
}

func TestParseGatewayRequestWithSessionContextStabilizesChatCompletionsHash(t *testing.T) {
	svc := &service.GatewayService{}
	c, _ := testutil.NewGinTestContext(http.MethodPost, "/v1/chat/completions", "")
	c.Request.Header.Set("User-Agent", "litellm-proxy")
	c.Request.Header.Set("X-Real-User-Id", "xiangyi.kong@happyelements.com")

	round1 := parseGatewayRequestWithSessionContext(c, 42, []byte(`{
		"model":"claude-opus-4-6",
		"messages":[{"role":"user","content":"review this repository"}]
	}`), "chat_completions", "claude-opus-4-6", false)
	round2 := parseGatewayRequestWithSessionContext(c, 42, []byte(`{
		"model":"claude-opus-4-6",
		"messages":[
			{"role":"user","content":"review this repository"},
			{"role":"assistant","content":"I found the gateway handlers."},
			{"role":"user","content":"continue with a focused fix"}
		]
	}`), "chat_completions", "claude-opus-4-6", false)

	require.Equal(t, "xiangyi.kong@happyelements.com", round1.SessionContext.RealUserID)
	require.Equal(t, svc.GenerateSessionHash(round1), svc.GenerateSessionHash(round2))
}

func TestParseGatewayRequestWithSessionContextStabilizesResponsesHash(t *testing.T) {
	svc := &service.GatewayService{}
	c, _ := testutil.NewGinTestContext(http.MethodPost, "/v1/responses", "")
	c.Request.Header.Set("User-Agent", "litellm-proxy")
	c.Request.Header.Set("X-Real-User-Id", "xiangyi.kong@happyelements.com")

	round1 := parseGatewayRequestWithSessionContext(c, 42, []byte(`{
		"model":"claude-opus-4-6",
		"input":[{"role":"user","content":[{"type":"input_text","text":"review this repository"}]}]
	}`), "responses", "claude-opus-4-6", false)
	round2 := parseGatewayRequestWithSessionContext(c, 42, []byte(`{
		"model":"claude-opus-4-6",
		"input":[
			{"role":"user","content":[{"type":"input_text","text":"review this repository"}]},
			{"role":"assistant","content":[{"type":"output_text","text":"I found the gateway handlers."}]},
			{"role":"user","content":[{"type":"input_text","text":"continue with a focused fix"}]}
		]
	}`), "responses", "claude-opus-4-6", false)

	require.Equal(t, "xiangyi.kong@happyelements.com", round1.SessionContext.RealUserID)
	require.Equal(t, svc.GenerateSessionHash(round1), svc.GenerateSessionHash(round2))
}
