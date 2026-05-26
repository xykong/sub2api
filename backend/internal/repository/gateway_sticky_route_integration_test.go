//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/server/routes"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	redisclient "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestClaudeSubscriptionChatCompletionsRouteReusesStickyAccountForGrowingContext(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := testEntClient(t)
	rdb := testRedis(t)
	cfg := routeStickyIntegrationConfig()
	upstream := newAnthropicRouteRecorder(t)
	defer upstream.Close()

	user := mustCreateUser(t, client, &service.User{
		Email:       fmt.Sprintf("sticky-route-%d@example.com", time.Now().UnixNano()),
		Balance:     100,
		Concurrency: 5,
	})
	group := mustCreateGroup(t, client, &service.Group{
		Name:             fmt.Sprintf("sticky-route-group-%d", time.Now().UnixNano()),
		Platform:         service.PlatformAnthropic,
		Status:           service.StatusActive,
		SubscriptionType: service.SubscriptionTypeStandard,
		RateMultiplier:   1,
	})
	user.AllowedGroups = []int64{group.ID}
	apiKeyValue := fmt.Sprintf("sk-sticky-route-%d", time.Now().UnixNano())
	apiKey := mustCreateApiKey(t, client, &service.APIKey{
		UserID:  user.ID,
		Key:     apiKeyValue,
		Name:    "sticky route e2e",
		GroupID: &group.ID,
		Status:  service.StatusActive,
	})

	firstAccount := mustCreateAccount(t, client, routeStickyAccount("route-sticky-account-1", upstream.URL(), 1))
	secondAccount := mustCreateAccount(t, client, routeStickyAccount("route-sticky-account-2", upstream.URL(), 2))
	mustBindAccountToGroup(t, client, firstAccount.ID, group.ID, 1)
	mustBindAccountToGroup(t, client, secondAccount.ID, group.ID, 2)

	tokenCache := NewGeminiTokenCache(rdb)
	require.NoError(t, tokenCache.SetAccessToken(ctx, service.ClaudeTokenCacheKey(firstAccount), "token-account-1", time.Hour))
	require.NoError(t, tokenCache.SetAccessToken(ctx, service.ClaudeTokenCacheKey(secondAccount), "token-account-2", time.Hour))

	router := buildRouteStickyIntegrationRouter(t, client, rdb, cfg)

	firstBody := `{"model":"claude-opus-4-6","stream":false,"messages":[{"role":"user","content":"Please remember alpha."}]}`
	secondBody := `{"model":"claude-opus-4-6","stream":false,"messages":[{"role":"user","content":"Please remember alpha."},{"role":"assistant","content":"I will remember alpha."},{"role":"user","content":"Now continue with beta and a longer growing context."}]}`

	firstResp := postRouteStickyChatCompletion(t, router, apiKeyValue, firstBody)
	require.Equal(t, http.StatusOK, firstResp.Code, firstResp.Body.String())

	secondResp := postRouteStickyChatCompletion(t, router, apiKeyValue, secondBody)
	require.Equal(t, http.StatusOK, secondResp.Code, secondResp.Body.String())

	authHeaders := upstream.authorizationHeaders()
	require.Len(t, authHeaders, 2)
	require.Equal(t, authHeaders[0], authHeaders[1], "same real user should reuse the sticky account across growing context")
	require.Contains(t, []string{"Bearer token-account-1", "Bearer token-account-2"}, authHeaders[0])

	hashSvc := service.NewGatewayService(nil, nil, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	sessionHash := hashSvc.GenerateSessionHash(&service.ParsedRequest{
		SessionContext: &service.SessionContext{
			ClientIP:   "192.0.2.10",
			UserAgent:  "route-sticky-e2e",
			APIKeyID:   apiKey.ID,
			RealUserID: "route-real-user-1",
		},
	})
	boundAccountID, err := NewGatewayCache(rdb).GetSessionAccountID(ctx, group.ID, sessionHash)
	require.NoError(t, err)
	if authHeaders[0] == "Bearer token-account-1" {
		require.Equal(t, firstAccount.ID, boundAccountID)
	} else {
		require.Equal(t, secondAccount.ID, boundAccountID)
	}
}

func routeStickyIntegrationConfig() *config.Config {
	return &config.Config{
		RunMode: config.RunModeSimple,
		Default: config.DefaultConfig{
			APIKeyPrefix:   "sk-",
			RateMultiplier: 1,
		},
		Gateway: config.GatewayConfig{
			MaxBodySize:                  1 << 20,
			UpstreamResponseReadMaxBytes: config.DefaultUpstreamResponseReadMaxBytes,
			ConnectionPoolIsolation:      config.ConnectionPoolIsolationAccountProxy,
			MaxAccountSwitches:           1,
			Scheduling: config.GatewaySchedulingConfig{
				LoadBatchEnabled:         true,
				StickySessionMaxWaiting:  1,
				StickySessionWaitTimeout: time.Second,
				FallbackMaxWaiting:       1,
				FallbackWaitTimeout:      time.Second,
			},
		},
		Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{
				Enabled:           false,
				AllowInsecureHTTP: true,
				AllowPrivateHosts: true,
			},
		},
		Concurrency: config.ConcurrencyConfig{
			PingInterval: 1,
		},
	}
}

func routeStickyAccount(name string, upstreamURL string, priority int) *service.Account {
	return &service.Account{
		Name:        name,
		Platform:    service.PlatformAnthropic,
		Type:        service.AccountTypeOAuth,
		Status:      service.StatusActive,
		Schedulable: true,
		Concurrency: 3,
		Priority:    priority,
		Credentials: map[string]any{
			"access_token": "seeded-through-redis-token-cache",
		},
		Extra: map[string]any{
			"custom_base_url_enabled": true,
			"custom_base_url":         upstreamURL,
		},
	}
}

func buildRouteStickyIntegrationRouter(t *testing.T, client *dbent.Client, rdb *redisclient.Client, cfg *config.Config) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	accountRepo := NewAccountRepository(client, integrationDB, NewSchedulerCache(rdb))
	groupRepo := NewGroupRepository(client, integrationDB)
	userRepo := NewUserRepository(client, integrationDB)
	apiKeyRepo := NewAPIKeyRepository(client, integrationDB)
	userSubRepo := NewUserSubscriptionRepository(client)
	userGroupRateRepo := NewUserGroupRateRepository(integrationDB)
	usageLogRepo := NewUsageLogRepository(client, integrationDB)
	usageBillingRepo := NewUsageBillingRepository(client, integrationDB)
	gatewayCache := NewGatewayCache(rdb)
	billingCache := NewBillingCache(rdb)
	userRPMCache := NewUserRPMCache(rdb)
	billingCacheService := service.NewBillingCacheService(billingCache, userRepo, userSubRepo, apiKeyRepo, userRPMCache, userGroupRateRepo, cfg)
	t.Cleanup(billingCacheService.Stop)
	apiKeyCache := NewAPIKeyCache(rdb)
	apiKeyService := service.NewAPIKeyService(apiKeyRepo, userRepo, groupRepo, userSubRepo, userGroupRateRepo, apiKeyCache, cfg)
	subscriptionService := service.NewSubscriptionService(groupRepo, userSubRepo, billingCacheService, client, cfg)
	t.Cleanup(subscriptionService.Stop)
	pricingService := service.NewPricingService(cfg, nil)
	billingService := service.NewBillingService(cfg, pricingService)
	concurrencyCache := NewConcurrencyCache(rdb, 15, 60)
	concurrencyService := service.NewConcurrencyService(concurrencyCache)
	tokenCache := NewGeminiTokenCache(rdb)
	claudeTokenProvider := service.NewClaudeTokenProvider(accountRepo, tokenCache, nil)
	sessionLimitCache := NewSessionLimitCache(rdb, 5)
	rpmCache := NewRPMCache(rdb)
	deferredService := &service.DeferredService{}
	gatewayService := service.NewGatewayService(
		accountRepo,
		groupRepo,
		usageLogRepo,
		usageBillingRepo,
		userRepo,
		userSubRepo,
		userGroupRateRepo,
		gatewayCache,
		cfg,
		nil,
		concurrencyService,
		billingService,
		nil,
		billingCacheService,
		nil,
		NewHTTPUpstream(cfg),
		deferredService,
		claudeTokenProvider,
		sessionLimitCache,
		rpmCache,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)
	gatewayHandler := handler.NewGatewayHandler(
		gatewayService,
		nil,
		nil,
		nil,
		concurrencyService,
		billingCacheService,
		nil,
		apiKeyService,
		nil,
		nil,
		nil,
		nil,
		cfg,
		nil,
	)

	router := gin.New()
	routes.RegisterGatewayRoutes(
		router,
		&handler.Handlers{Gateway: gatewayHandler},
		middleware.NewAPIKeyAuthMiddleware(apiKeyService, subscriptionService, cfg),
		apiKeyService,
		subscriptionService,
		nil,
		nil,
		cfg,
		nil,
	)
	return router
}

func postRouteStickyChatCompletion(t *testing.T, router http.Handler, apiKey string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Real-User-Id", "route-real-user-1")
	req.Header.Set("User-Agent", "route-sticky-e2e")
	req.RemoteAddr = "192.0.2.10:12345"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

type anthropicRouteRecorder struct {
	server *httptest.Server
	mu     sync.Mutex
	auths  []string
}

func newAnthropicRouteRecorder(t *testing.T) *anthropicRouteRecorder {
	t.Helper()
	recorder := &anthropicRouteRecorder{}
	recorder.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, "/v1/messages", r.URL.Path)
		require.True(t, strings.Contains(r.URL.RawQuery, "beta=true"))
		require.True(t, json.Valid(body), "upstream should receive a real JSON Anthropic request")

		recorder.mu.Lock()
		recorder.auths = append(recorder.auths, r.Header.Get("Authorization"))
		recorder.mu.Unlock()

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("x-request-id", fmt.Sprintf("route-sticky-%d", time.Now().UnixNano()))
		_, _ = w.Write([]byte(strings.Join([]string{
			"event: message_start",
			`data: {"type":"message_start","message":{"id":"msg_route_sticky","type":"message","role":"assistant","content":[],"model":"claude-opus-4-6","stop_reason":"","usage":{"input_tokens":8,"output_tokens":0,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}`,
			"",
			"event: content_block_start",
			`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":"sticky ok"}}`,
			"",
			"event: content_block_delta",
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":" sticky ok"}}`,
			"",
			"event: message_delta",
			`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":4}}`,
			"",
			"event: message_stop",
			`data: {"type":"message_stop"}`,
			"",
		}, "\n")))
	}))
	return recorder
}

func (r *anthropicRouteRecorder) Close() {
	r.server.Close()
}

func (r *anthropicRouteRecorder) authorizationHeaders() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.auths...)
}

func (r *anthropicRouteRecorder) URL() string {
	return r.server.URL
}
