package service

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const realUserCachePrefix = "sso:user:"
const realUserCacheTTL = 24 * time.Hour

type RealUserResolverConfig struct {
	EmailDomain         string
	DefaultConcurrency  int
	SubscriptionGroupID int64
}

type RealUserResolverCache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
}

type RealUserResolverService struct {
	userRepo          realUserResolverUserRepo
	cache             RealUserResolverCache
	subAssigner       realUserSubscriptionAssigner
	authentikProvider AuthentikUserInfoProvider
	cfg               RealUserResolverConfig
}

type realUserResolverUserRepo interface {
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByID(ctx context.Context, id int64) (*User, error)
	Create(ctx context.Context, user *User) error
}

type realUserSubscriptionAssigner interface {
	AssignOrExtendSubscription(ctx context.Context, input *AssignSubscriptionInput) (*UserSubscription, bool, error)
}

func NewRealUserResolverService(
	userRepo realUserResolverUserRepo,
	cache RealUserResolverCache,
	subAssigner realUserSubscriptionAssigner,
	authentikProvider AuthentikUserInfoProvider,
	cfg RealUserResolverConfig,
) *RealUserResolverService {
	return &RealUserResolverService{
		userRepo:          userRepo,
		cache:             cache,
		subAssigner:       subAssigner,
		authentikProvider: authentikProvider,
		cfg:               cfg,
	}
}

func (s *RealUserResolverService) ResolveUser(ctx context.Context, uniqueID string) (*User, error) {
	uniqueID = strings.TrimSpace(uniqueID)
	if uniqueID == "" {
		return nil, fmt.Errorf("empty unique_id")
	}

	cacheKey := realUserCachePrefix + uniqueID

	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, cacheKey); err == nil && cached != "" {
			userID, parseErr := strconv.ParseInt(cached, 10, 64)
			if parseErr == nil {
				if user, getErr := s.userRepo.GetByID(ctx, userID); getErr == nil {
					return user, nil
				}
			}
		}
	}

	// When Authentik is enabled, require the user to exist in Authentik.
	// Without a valid Authentik record we reject the request outright.
	authentikInfo := s.lookupAuthentikInfo(ctx, uniqueID)

	if s.authentikProvider != nil && authentikInfo == nil {
		return nil, fmt.Errorf("user %q not found in Authentik SSO — login to SSO first", uniqueID)
	}

	if authentikInfo != nil && authentikInfo.Email != "" {
		if user, err := s.userRepo.GetByEmail(ctx, authentikInfo.Email); err == nil {
			return s.cacheAndReturn(ctx, cacheKey, user)
		}
	}

	fallbackEmail := uniqueID + "@" + s.cfg.EmailDomain
	if user, err := s.userRepo.GetByEmail(ctx, fallbackEmail); err == nil {
		return s.cacheAndReturn(ctx, cacheKey, user)
	}

	if s.authentikProvider != nil && (authentikInfo == nil || authentikInfo.Email == "") {
		return nil, fmt.Errorf("user %q has no email in Authentik SSO", uniqueID)
	}

	user, err := s.provisionUser(ctx, uniqueID, authentikInfo)
	if err != nil {
		return nil, fmt.Errorf("provision user %q: %w", uniqueID, err)
	}

	return s.cacheAndReturn(ctx, cacheKey, user)
}

func (s *RealUserResolverService) cacheAndReturn(ctx context.Context, cacheKey string, user *User) (*User, error) {
	if s.cfg.SubscriptionGroupID > 0 && s.subAssigner != nil {
		_, _, _ = s.subAssigner.AssignOrExtendSubscription(ctx, &AssignSubscriptionInput{
			UserID:       user.ID,
			GroupID:      s.cfg.SubscriptionGroupID,
			ValidityDays: 36500,
			Notes:        "auto-provisioned via X-Real-User-Id",
		})
	}

	if s.cache != nil {
		_ = s.cache.Set(ctx, cacheKey, strconv.FormatInt(user.ID, 10))
	}

	return user, nil
}

func (s *RealUserResolverService) lookupAuthentikInfo(ctx context.Context, uniqueID string) *AuthentikUserInfo {
	if s.authentikProvider == nil {
		return nil
	}
	info, err := s.authentikProvider.GetUserByUniqueID(ctx, uniqueID)
	if err != nil {
		log.Printf("[RealUserResolver] authentik lookup failed for %q: %v", uniqueID, err)
		return nil
	}
	return info
}

func (s *RealUserResolverService) provisionUser(ctx context.Context, uniqueID string, authentikInfo *AuthentikUserInfo) (*User, error) {
	concurrency := s.cfg.DefaultConcurrency
	if concurrency <= 0 {
		concurrency = 5
	}

	email := uniqueID + "@" + s.cfg.EmailDomain
	username := uniqueID

	if authentikInfo != nil {
		if authentikInfo.Email != "" {
			email = authentikInfo.Email
		}
		if authentikInfo.DisplayName != "" {
			username = authentikInfo.DisplayName
		}
	}

	dummyHash, _ := bcrypt.GenerateFromPassword([]byte("!disabled-sso-"+uniqueID), bcrypt.MinCost)

	user := &User{
		Email:        email,
		Username:     username,
		PasswordHash: string(dummyHash),
		Role:         RoleUser,
		Status:       StatusActive,
		Balance:      1000000,
		Concurrency:  concurrency,
		SignupSource:  "email",
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			if existing, getErr := s.userRepo.GetByEmail(ctx, email); getErr == nil {
				return existing, nil
			}
		}
		return nil, err
	}

	return user, nil
}
