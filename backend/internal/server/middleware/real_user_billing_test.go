package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubRealUserResolver struct {
	user *service.User
	err  error
}

func (s *stubRealUserResolver) ResolveUser(_ context.Context, _ string) (*service.User, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.user, nil
}

type stubSubServiceForBilling struct {
	sub *service.UserSubscription
	err error
}

func (s *stubSubServiceForBilling) GetActiveSubscription(_ context.Context, _, _ int64) (*service.UserSubscription, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.sub, nil
}

func setupGinContext(header string, apiKey *service.APIKey) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, _ := http.NewRequest("POST", "/v1/messages", nil)
	if header != "" {
		req.Header.Set("X-Real-User-Id", header)
	}
	c.Request = req

	if apiKey != nil {
		c.Set(string(ContextKeyAPIKey), apiKey)
		c.Set(string(ContextKeyUser), AuthSubject{
			UserID:      apiKey.User.ID,
			Concurrency: apiKey.User.Concurrency,
		})
		c.Set(string(ContextKeyUserRole), apiKey.User.Role)
	}
	return c, w
}

func TestRealUserBilling_NoHeader_PassThrough(t *testing.T) {
	origUser := &service.User{ID: 1, Role: "user", Concurrency: 5}
	origKey := &service.APIKey{ID: 10, UserID: 1, User: origUser}

	c, w := setupGinContext("", origKey)

	mw := NewRealUserBillingMiddleware(nil, nil)
	mw(c)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.False(t, c.IsAborted())

	resultKey, ok := GetAPIKeyFromContext(c)
	require.True(t, ok)
	assert.Equal(t, int64(10), resultKey.ID)

	_, hasOrigKey := c.Get(string(ContextKeyAuthenticatedAPIKey))
	assert.False(t, hasOrigKey)
}

func TestRealUserBilling_WithHeader_OverwritesBillingContext(t *testing.T) {
	origUser := &service.User{ID: 1, Role: "user", Concurrency: 5}
	groupID := int64(42)
	origKey := &service.APIKey{
		ID: 10, UserID: 1, User: origUser, GroupID: &groupID,
		Group: &service.Group{ID: 42},
	}

	resolvedUser := &service.User{ID: 99, Role: "user", Concurrency: 3, Email: "alice@happyelements.com"}
	resolver := &stubRealUserResolver{user: resolvedUser}

	activeSub := &service.UserSubscription{ID: 5, UserID: 99, GroupID: 42, Status: "active"}
	subSvc := &stubSubServiceForBilling{sub: activeSub}

	c, w := setupGinContext("alice", origKey)

	mw := NewRealUserBillingMiddleware(resolver, subSvc)
	mw(c)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.False(t, c.IsAborted())

	clonedKey, ok := GetAPIKeyFromContext(c)
	require.True(t, ok)
	assert.Equal(t, int64(99), clonedKey.UserID)
	assert.Equal(t, resolvedUser, clonedKey.User)
	assert.NotEqual(t, origKey, clonedKey)

	authKey, hasOrigKey := c.Get(string(ContextKeyAuthenticatedAPIKey))
	require.True(t, hasOrigKey)
	assert.Equal(t, origKey, authKey)

	subject, ok := GetAuthSubjectFromContext(c)
	require.True(t, ok)
	assert.Equal(t, int64(99), subject.UserID)
	assert.Equal(t, 3, subject.Concurrency)

	sub, ok := GetSubscriptionFromContext(c)
	require.True(t, ok)
	assert.Equal(t, int64(5), sub.ID)
}

func TestRealUserBilling_ResolverFails_Returns500(t *testing.T) {
	origUser := &service.User{ID: 1, Role: "user", Concurrency: 5}
	origKey := &service.APIKey{ID: 10, UserID: 1, User: origUser}

	resolver := &stubRealUserResolver{err: errors.New("db down")}

	c, w := setupGinContext("broken-user", origKey)

	mw := NewRealUserBillingMiddleware(resolver, nil)
	mw(c)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.True(t, c.IsAborted())
}

func TestRealUserBilling_NoAPIKeyInContext_NoOp(t *testing.T) {
	c, w := setupGinContext("alice", nil)

	resolver := &stubRealUserResolver{user: &service.User{ID: 99}}

	mw := NewRealUserBillingMiddleware(resolver, nil)
	mw(c)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.False(t, c.IsAborted())
}

func TestRealUserBilling_NoSubscriptionService_SkipsSubscription(t *testing.T) {
	origUser := &service.User{ID: 1, Role: "user", Concurrency: 5}
	groupID := int64(42)
	origKey := &service.APIKey{
		ID: 10, UserID: 1, User: origUser, GroupID: &groupID,
		Group: &service.Group{ID: 42},
	}

	resolvedUser := &service.User{ID: 99, Role: "user", Concurrency: 3}
	resolver := &stubRealUserResolver{user: resolvedUser}

	c, _ := setupGinContext("alice", origKey)

	mw := NewRealUserBillingMiddleware(resolver, nil)
	mw(c)

	assert.False(t, c.IsAborted())

	_, ok := GetSubscriptionFromContext(c)
	assert.False(t, ok)
}
