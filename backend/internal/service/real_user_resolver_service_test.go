package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubUserRepoForResolver struct {
	users       map[string]*User
	createErr   error
	getByIDErr  error
	createCalls int
	mu          sync.Mutex
}

func (r *stubUserRepoForResolver) GetByEmail(_ context.Context, email string) (*User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.users[email]; ok {
		return u, nil
	}
	return nil, errors.New("user not found")
}

func (r *stubUserRepoForResolver) Create(_ context.Context, user *User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.createCalls++
	if r.createErr != nil {
		return r.createErr
	}
	user.ID = int64(100 + r.createCalls)
	if r.users == nil {
		r.users = make(map[string]*User)
	}
	r.users[user.Email] = user
	return nil
}

func (r *stubUserRepoForResolver) GetByID(_ context.Context, id int64) (*User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.getByIDErr != nil {
		return nil, r.getByIDErr
	}
	for _, u := range r.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, errors.New("user not found")
}

type stubSubscriptionAssigner struct {
	calls []AssignSubscriptionInput
	err   error
}

func (s *stubSubscriptionAssigner) AssignOrExtendSubscription(_ context.Context, input *AssignSubscriptionInput) (*UserSubscription, bool, error) {
	s.calls = append(s.calls, *input)
	if s.err != nil {
		return nil, false, s.err
	}
	return &UserSubscription{ID: 1, UserID: input.UserID, GroupID: input.GroupID, Status: SubscriptionStatusActive}, false, nil
}

type stubRedisForResolver struct {
	store map[string]string
	mu    sync.Mutex
}

func (r *stubRedisForResolver) Get(_ context.Context, key string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if v, ok := r.store[key]; ok {
		return v, nil
	}
	return "", errors.New("not found")
}

func (r *stubRedisForResolver) Set(_ context.Context, key, value string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.store == nil {
		r.store = make(map[string]string)
	}
	r.store[key] = value
	return nil
}

type stubAuthentikProvider struct {
	users map[string]*AuthentikUserInfo
	err   error
}

func (s *stubAuthentikProvider) GetUserByUniqueID(_ context.Context, uniqueID string) (*AuthentikUserInfo, error) {
	if s.err != nil {
		return nil, s.err
	}
	if info, ok := s.users[uniqueID]; ok {
		return info, nil
	}
	return nil, nil
}

func TestRealUserResolverService_ResolveUser_NewUser(t *testing.T) {
	repo := &stubUserRepoForResolver{users: make(map[string]*User)}
	cache := &stubRedisForResolver{store: make(map[string]string)}
	subAssigner := &stubSubscriptionAssigner{}

	svc := NewRealUserResolverService(repo, cache, subAssigner, nil, RealUserResolverConfig{
		EmailDomain:         "happyelements.com",
		DefaultConcurrency:  5,
		SubscriptionGroupID: 42,
	})

	user, err := svc.ResolveUser(context.Background(), "alice")
	require.NoError(t, err)
	require.NotNil(t, user)
	assert.Equal(t, "alice@happyelements.com", user.Email)
	assert.Equal(t, "alice", user.Username)
	assert.Equal(t, RoleUser, user.Role)
	assert.Equal(t, StatusActive, user.Status)
	assert.Equal(t, 5, user.Concurrency)

	require.Len(t, subAssigner.calls, 1)
	assert.Equal(t, user.ID, subAssigner.calls[0].UserID)
	assert.Equal(t, int64(42), subAssigner.calls[0].GroupID)

	cached, err := cache.Get(context.Background(), "sso:user:alice")
	require.NoError(t, err)
	assert.NotEmpty(t, cached)
}

func TestRealUserResolverService_ResolveUser_NewUser_WithAuthentik(t *testing.T) {
	repo := &stubUserRepoForResolver{users: make(map[string]*User)}
	cache := &stubRedisForResolver{store: make(map[string]string)}
	subAssigner := &stubSubscriptionAssigner{}
	authentik := &stubAuthentikProvider{
		users: map[string]*AuthentikUserInfo{
			"C202487": {
				Email:       "xiangyi.kong@happyelements.com",
				DisplayName: "孔祥一",
				Username:    "xiangyi.kong",
				UniqueID:    "C202487",
			},
		},
	}

	svc := NewRealUserResolverService(repo, cache, subAssigner, authentik, RealUserResolverConfig{
		EmailDomain:         "happyelements.com",
		DefaultConcurrency:  5,
		SubscriptionGroupID: 42,
	})

	user, err := svc.ResolveUser(context.Background(), "C202487")
	require.NoError(t, err)
	require.NotNil(t, user)
	assert.Equal(t, "xiangyi.kong@happyelements.com", user.Email)
	assert.Equal(t, "孔祥一", user.Username)
	assert.Equal(t, RoleUser, user.Role)
	assert.Equal(t, StatusActive, user.Status)
}

func TestRealUserResolverService_ResolveUser_AuthentikEnabled_UserNotFound_Rejected(t *testing.T) {
	repo := &stubUserRepoForResolver{users: make(map[string]*User)}
	cache := &stubRedisForResolver{store: make(map[string]string)}
	subAssigner := &stubSubscriptionAssigner{}
	authentik := &stubAuthentikProvider{
		users: map[string]*AuthentikUserInfo{},
	}

	svc := NewRealUserResolverService(repo, cache, subAssigner, authentik, RealUserResolverConfig{
		EmailDomain:         "happyelements.com",
		DefaultConcurrency:  5,
		SubscriptionGroupID: 42,
	})

	_, err := svc.ResolveUser(context.Background(), "C999999")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in Authentik")
	assert.Equal(t, 0, repo.createCalls)
}

func TestRealUserResolverService_ResolveUser_AuthentikEnabled_LookupError_Rejected(t *testing.T) {
	repo := &stubUserRepoForResolver{users: make(map[string]*User)}
	cache := &stubRedisForResolver{store: make(map[string]string)}
	subAssigner := &stubSubscriptionAssigner{}
	authentik := &stubAuthentikProvider{
		err: errors.New("authentik unreachable"),
	}

	svc := NewRealUserResolverService(repo, cache, subAssigner, authentik, RealUserResolverConfig{
		EmailDomain:         "happyelements.com",
		DefaultConcurrency:  5,
		SubscriptionGroupID: 42,
	})

	_, err := svc.ResolveUser(context.Background(), "C999999")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in Authentik")
	assert.Equal(t, 0, repo.createCalls)
}

func TestRealUserResolverService_ResolveUser_ExistingUser_ByRealEmail(t *testing.T) {
	existingUser := &User{
		ID: 99, Email: "xiangyi.kong@happyelements.com", Username: "孔祥一",
		Role: RoleUser, Status: StatusActive, Concurrency: 10,
	}
	repo := &stubUserRepoForResolver{users: map[string]*User{existingUser.Email: existingUser}}
	cache := &stubRedisForResolver{store: make(map[string]string)}
	subAssigner := &stubSubscriptionAssigner{}
	authentik := &stubAuthentikProvider{
		users: map[string]*AuthentikUserInfo{
			"C202487": {
				Email:       "xiangyi.kong@happyelements.com",
				DisplayName: "孔祥一",
				UniqueID:    "C202487",
			},
		},
	}

	svc := NewRealUserResolverService(repo, cache, subAssigner, authentik, RealUserResolverConfig{
		EmailDomain:         "happyelements.com",
		DefaultConcurrency:  5,
		SubscriptionGroupID: 42,
	})

	user, err := svc.ResolveUser(context.Background(), "C202487")
	require.NoError(t, err)
	assert.Equal(t, int64(99), user.ID)
	assert.Equal(t, "xiangyi.kong@happyelements.com", user.Email)
	assert.Equal(t, 0, repo.createCalls)
}

func TestRealUserResolverService_ResolveUser_ExistingUser(t *testing.T) {
	existingUser := &User{
		ID: 99, Email: "bob@happyelements.com", Username: "bob",
		Role: RoleUser, Status: StatusActive, Concurrency: 10,
	}
	repo := &stubUserRepoForResolver{users: map[string]*User{existingUser.Email: existingUser}}
	cache := &stubRedisForResolver{store: make(map[string]string)}
	subAssigner := &stubSubscriptionAssigner{}

	svc := NewRealUserResolverService(repo, cache, subAssigner, nil, RealUserResolverConfig{
		EmailDomain:         "happyelements.com",
		DefaultConcurrency:  5,
		SubscriptionGroupID: 42,
	})

	user, err := svc.ResolveUser(context.Background(), "bob")
	require.NoError(t, err)
	assert.Equal(t, int64(99), user.ID)
	assert.Equal(t, 10, user.Concurrency)

	assert.Equal(t, 0, repo.createCalls)
	require.Len(t, subAssigner.calls, 1)
}

func TestRealUserResolverService_ResolveUser_CachedHit(t *testing.T) {
	existingUser := &User{
		ID: 77, Email: "carol@happyelements.com", Username: "carol",
		Role: RoleUser, Status: StatusActive, Concurrency: 5,
	}
	repo := &stubUserRepoForResolver{users: map[string]*User{existingUser.Email: existingUser}}
	cache := &stubRedisForResolver{store: map[string]string{"sso:user:carol": "77"}}
	subAssigner := &stubSubscriptionAssigner{}

	svc := NewRealUserResolverService(repo, cache, subAssigner, nil, RealUserResolverConfig{
		EmailDomain:         "happyelements.com",
		DefaultConcurrency:  5,
		SubscriptionGroupID: 42,
	})

	user, err := svc.ResolveUser(context.Background(), "carol")
	require.NoError(t, err)
	assert.Equal(t, int64(77), user.ID)

	assert.Equal(t, 0, repo.createCalls)
	assert.Len(t, subAssigner.calls, 0)
}

func TestRealUserResolverService_ResolveUser_EmptyUniqueID(t *testing.T) {
	svc := NewRealUserResolverService(nil, nil, nil, nil, RealUserResolverConfig{})

	_, err := svc.ResolveUser(context.Background(), "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty")
}

func TestRealUserResolverService_ResolveUser_CreateFailsDuplicateKey(t *testing.T) {
	existingUser := &User{
		ID: 88, Email: "dave@happyelements.com", Username: "dave",
		Role: RoleUser, Status: StatusActive, Concurrency: 5,
	}
	repo := &stubUserRepoForResolver{
		users:     make(map[string]*User),
		createErr: errors.New("duplicate key value violates unique constraint"),
	}
	cache := &stubRedisForResolver{store: make(map[string]string)}
	subAssigner := &stubSubscriptionAssigner{}

	svc := NewRealUserResolverService(repo, cache, subAssigner, nil, RealUserResolverConfig{
		EmailDomain:         "happyelements.com",
		DefaultConcurrency:  5,
		SubscriptionGroupID: 42,
	})

	repo.mu.Lock()
	repo.users[existingUser.Email] = existingUser
	repo.mu.Unlock()

	user, err := svc.ResolveUser(context.Background(), "dave")
	require.NoError(t, err)
	assert.Equal(t, int64(88), user.ID)
}

func TestRealUserResolverService_NoSubscriptionGroupID(t *testing.T) {
	repo := &stubUserRepoForResolver{users: make(map[string]*User)}
	cache := &stubRedisForResolver{store: make(map[string]string)}
	subAssigner := &stubSubscriptionAssigner{}

	svc := NewRealUserResolverService(repo, cache, subAssigner, nil, RealUserResolverConfig{
		EmailDomain:         "happyelements.com",
		DefaultConcurrency:  5,
		SubscriptionGroupID: 0,
	})

	user, err := svc.ResolveUser(context.Background(), "eve")
	require.NoError(t, err)
	require.NotNil(t, user)

	assert.Len(t, subAssigner.calls, 0)
}
