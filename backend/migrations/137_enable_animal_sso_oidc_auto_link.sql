-- Enable verified-email auto-linking for the trusted internal Animal SSO OIDC provider.
-- The code path still requires a fully validated OIDC callback and an upstream
-- email_verified=true claim before binding the current OIDC subject to an
-- existing active account by normalized email.
INSERT INTO settings (key, value, updated_at)
VALUES ('oidc_connect_auto_link_verified_email', 'true', NOW())
ON CONFLICT (key) DO UPDATE
SET value = EXCLUDED.value,
    updated_at = EXCLUDED.updated_at;
