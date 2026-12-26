CREATE INDEX secrets_vault_id_idx          ON secrets (vault_id);
CREATE INDEX secret_versions_secret_id_idx ON secret_versions (secret_id);
CREATE INDEX refresh_tokens_user_id_idx    ON refresh_tokens (user_id);
CREATE INDEX saved_filters_owner_idx       ON saved_filters (workspace_id, user_id, vault_id);
