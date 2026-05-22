-- Enable Animal SSO OIDC login for the production sub2api deployment.
--
-- sub2api resolves effective OIDC config by starting from config.yaml/env and
-- then applying DB-backed settings overrides. Historical environments may have
-- oidc_connect_* rows created from earlier Admin UI edits or defaults, so this
-- migration records the intended Authentik-backed values in the settings table.

INSERT INTO settings (key, value, updated_at)
VALUES
    ('oidc_connect_enabled', 'true', NOW()),
    ('oidc_connect_provider_name', 'Animal SSO', NOW()),
    ('oidc_connect_client_id', 'sub2api', NOW()),
    ('oidc_connect_issuer_url', 'https://auth.kxxxl.com/application/o/sub2api/', NOW()),
    ('oidc_connect_discovery_url', '', NOW()),
    ('oidc_connect_authorize_url', '', NOW()),
    ('oidc_connect_token_url', '', NOW()),
    ('oidc_connect_userinfo_url', '', NOW()),
    ('oidc_connect_jwks_url', '', NOW()),
    ('oidc_connect_scopes', 'openid email profile', NOW()),
    ('oidc_connect_redirect_url', 'https://sub2api.kxxxl.com/api/v1/auth/oauth/oidc/callback', NOW()),
    ('oidc_connect_frontend_redirect_url', '/auth/oidc/callback', NOW()),
    ('oidc_connect_token_auth_method', 'client_secret_post', NOW()),
    ('oidc_connect_use_pkce', 'false', NOW()),
    ('oidc_connect_validate_id_token', 'true', NOW()),
    ('oidc_connect_allowed_signing_algs', 'RS256,ES256,PS256', NOW()),
    ('oidc_connect_clock_skew_seconds', '120', NOW()),
    ('oidc_connect_require_email_verified', 'false', NOW()),
    ('oidc_connect_userinfo_email_path', '', NOW()),
    ('oidc_connect_userinfo_id_path', '', NOW()),
    ('oidc_connect_userinfo_username_path', '', NOW())
ON CONFLICT (key) DO UPDATE
SET value = EXCLUDED.value,
    updated_at = NOW();
