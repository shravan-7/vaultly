-- Search and filtering (Slice 5.4). Substring search over a secret's label,
-- description and tags was an unindexed ILIKE; trigram indexes make it use an
-- index for queries of 3 or more characters. Values are encrypted and never
-- searched.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- The tags as one string, for one trigram index over them. IMMUTABLE so it can
-- be indexed (array_to_string over text[] is only STABLE).
CREATE FUNCTION secret_tags_text(tags TEXT[]) RETURNS TEXT
LANGUAGE sql IMMUTABLE PARALLEL SAFE
AS $$ SELECT array_to_string(tags, ' ') $$;

CREATE INDEX secrets_label_trgm_idx       ON secrets USING gin (label gin_trgm_ops);
CREATE INDEX secrets_description_trgm_idx ON secrets USING gin (description gin_trgm_ops);
CREATE INDEX secrets_tags_trgm_idx        ON secrets USING gin (secret_tags_text(tags) gin_trgm_ops);

-- The list's sort: most recently updated first within a vault, id as the
-- tie-breaker, matching the keyset cursor.
CREATE INDEX secrets_vault_updated_idx ON secrets (vault_id, updated_at DESC, id);
