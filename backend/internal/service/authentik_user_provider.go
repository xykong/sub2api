package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// AuthentikUserInfo holds user information retrieved from Authentik.
type AuthentikUserInfo struct {
	Email       string
	DisplayName string
	Username    string
	UniqueID    string
}

// AuthentikUserInfoProvider looks up user information from Authentik by unique_id (employee number).
type AuthentikUserInfoProvider interface {
	// GetUserByUniqueID queries Authentik for a user with the given sso_unique_id attribute.
	// Returns nil without error if the user is not found in Authentik.
	GetUserByUniqueID(ctx context.Context, uniqueID string) (*AuthentikUserInfo, error)
}

// AuthentikUserInfoProviderConfig holds configuration for the Authentik API client.
type AuthentikUserInfoProviderConfig struct {
	BaseURL      string // e.g. "https://auth.kxxxl.com"
	TokenURL     string // e.g. "https://auth.kxxxl.com/application/o/token/"
	ClientID     string
	ClientSecret string
}

type authentikUserInfoProvider struct {
	cfg        AuthentikUserInfoProviderConfig
	httpClient *http.Client

	mu          sync.Mutex
	cachedToken string
	tokenExpiry time.Time
}

// NewAuthentikUserInfoProvider creates a new Authentik user info provider.
func NewAuthentikUserInfoProvider(cfg AuthentikUserInfoProviderConfig) AuthentikUserInfoProvider {
	return &authentikUserInfoProvider{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// getAccessToken obtains an access token via client_credentials grant,
// caching it until shortly before expiry.
func (p *authentikUserInfoProvider) getAccessToken(ctx context.Context) (string, error) {
	p.mu.Lock()
	if p.cachedToken != "" && time.Now().Before(p.tokenExpiry) {
		token := p.cachedToken
		p.mu.Unlock()
		return token, nil
	}
	p.mu.Unlock()

	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", p.cfg.ClientID)
	form.Set("client_secret", p.cfg.ClientSecret)
	form.Set("scope", "goauthentik.io/api")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read token response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token request failed status=%d body=%s", resp.StatusCode, authentikTruncateLogValue(string(body), 512))
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
		TokenType   string `json:"token_type"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", fmt.Errorf("parse token response: %w", err)
	}
	if tokenResp.AccessToken == "" {
		return "", fmt.Errorf("empty access_token in response")
	}

	// Cache with 60-second safety margin.
	ttl := time.Duration(tokenResp.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	expiry := time.Now().Add(ttl - 60*time.Second)
	if expiry.Before(time.Now()) {
		expiry = time.Now().Add(30 * time.Second)
	}

	p.mu.Lock()
	p.cachedToken = tokenResp.AccessToken
	p.tokenExpiry = expiry
	p.mu.Unlock()

	return tokenResp.AccessToken, nil
}

// GetUserByUniqueID queries Authentik for a user with the given sso_unique_id attribute.
func (p *authentikUserInfoProvider) GetUserByUniqueID(ctx context.Context, uniqueID string) (*AuthentikUserInfo, error) {
	token, err := p.getAccessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("authentik get token: %w", err)
	}

	// Build URL: GET /api/v3/core/users/?attributes={"sso_unique_id":"<uniqueID>"}
	attrFilter, _ := json.Marshal(map[string]string{"sso_unique_id": uniqueID})
	apiURL := strings.TrimRight(p.cfg.BaseURL, "/") + "/api/v3/core/users/"

	u, err := url.Parse(apiURL)
	if err != nil {
		return nil, fmt.Errorf("parse api url: %w", err)
	}
	q := u.Query()
	q.Set("attributes", string(attrFilter))
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build user query request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("user query request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read user query response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("user query failed status=%d body=%s", resp.StatusCode, authentikTruncateLogValue(string(body), 512))
	}

	var result struct {
		Pagination struct {
			Count int `json:"count"`
		} `json:"pagination"`
		Results []struct {
			PK         int               `json:"pk"`
			Username   string            `json:"username"`
			Name       string            `json:"name"`
			Email      string            `json:"email"`
			IsActive   bool              `json:"is_active"`
			Attributes map[string]any    `json:"attributes"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse user query response: %w", err)
	}

	if result.Pagination.Count == 0 || len(result.Results) == 0 {
		log.Printf("[AuthentikUserProvider] user not found in Authentik for unique_id=%q", uniqueID)
		return nil, nil
	}

	user := result.Results[0]

	displayName := strings.TrimSpace(user.Name)
	if displayName == "" {
		if dn, ok := user.Attributes["display_name"].(string); ok && strings.TrimSpace(dn) != "" {
			displayName = strings.TrimSpace(dn)
		}
	}

	info := &AuthentikUserInfo{
		Email:       strings.TrimSpace(user.Email),
		DisplayName: displayName,
		Username:    strings.TrimSpace(user.Username),
		UniqueID:    uniqueID,
	}

	log.Printf("[AuthentikUserProvider] resolved unique_id=%q → email=%q name=%q", uniqueID, info.Email, info.DisplayName)
	return info, nil
}

func authentikTruncateLogValue(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
