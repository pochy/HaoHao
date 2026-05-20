CREATE TABLE password_reset_tokens (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT gen_random_uuid(),
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tenant_id BIGINT REFERENCES tenants(id) ON DELETE SET NULL,
    requested_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    token_hash TEXT NOT NULL CHECK (btrim(token_hash) <> ''),
    source TEXT NOT NULL CHECK (source IN ('self_service', 'tenant_admin')),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX password_reset_tokens_public_id_key
    ON password_reset_tokens(public_id);

CREATE UNIQUE INDEX password_reset_tokens_token_hash_key
    ON password_reset_tokens(token_hash);

CREATE INDEX password_reset_tokens_user_created_idx
    ON password_reset_tokens(user_id, created_at DESC);

CREATE INDEX password_reset_tokens_pending_idx
    ON password_reset_tokens(token_hash, expires_at)
    WHERE used_at IS NULL;
