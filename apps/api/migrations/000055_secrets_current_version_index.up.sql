-- See 000054: each version deleted also looks for the secret it's current in.
CREATE INDEX CONCURRENTLY IF NOT EXISTS secrets_current_version_id_idx ON secrets (current_version_id);
