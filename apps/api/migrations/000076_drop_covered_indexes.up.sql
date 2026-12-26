-- Each has the first columns of another index on its table, which answers
-- whatever it did. They only made writing slower.
DROP INDEX IF EXISTS secrets_vault_id_idx;          -- secrets_vault_updated_idx
DROP INDEX IF EXISTS secret_versions_secret_id_idx; -- secret_versions_number_unique_idx
DROP INDEX IF EXISTS refresh_tokens_user_id_idx;    -- refresh_tokens_family_idx
DROP INDEX IF EXISTS saved_filters_owner_idx;       -- saved_filters_name_key
