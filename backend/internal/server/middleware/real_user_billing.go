package middleware

import (
	"context"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type RealUserResolver interface {
	ResolveUser(ctx context.Context, uniqueID string) (*service.User, error)
}

type RealUserSubscriptionLoader interface {
	GetActiveSubscription(ctx context.Context, userID, groupID int64) (*service.UserSubscription, error)
}

func NewRealUserBillingMiddleware(
	resolver RealUserResolver,
	subLoader RealUserSubscriptionLoader,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		realUserID := strings.TrimSpace(c.GetHeader("X-Real-User-Id"))
		if realUserID == "" {
			c.Next()
			return
		}

		if resolver == nil {
			c.Next()
			return
		}

		origKey, ok := GetAPIKeyFromContext(c)
		if !ok {
			c.Next()
			return
		}

		resolvedUser, err := resolver.ResolveUser(c.Request.Context(), realUserID)
		if err != nil {
			AbortWithError(c, 500, "REAL_USER_RESOLVE_FAILED", "Failed to resolve real user")
			return
		}

		c.Set(string(ContextKeyAuthenticatedAPIKey), origKey)

		clonedKey := *origKey
		clonedKey.UserID = resolvedUser.ID
		clonedKey.User = resolvedUser
		c.Set(string(ContextKeyAPIKey), &clonedKey)

		c.Set(string(ContextKeyUser), AuthSubject{
			UserID:      resolvedUser.ID,
			Concurrency: resolvedUser.Concurrency,
		})
		c.Set(string(ContextKeyUserRole), resolvedUser.Role)

		if subLoader != nil && origKey.Group != nil {
			if sub, subErr := subLoader.GetActiveSubscription(c.Request.Context(), resolvedUser.ID, origKey.Group.ID); subErr == nil {
				c.Set(string(ContextKeySubscription), sub)
			}
		}

		c.Next()
	}
}
