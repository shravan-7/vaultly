-- A value can't be dropped from an enum: the type is made again without
-- it, and the links to the OpenID Connect provider go.
-- WARNING: an account made through single sign-on has no password; with its
-- link gone it gets back in only through "Forgot password".
DELETE FROM oauth_accounts WHERE provider = 'oidc';
ALTER TYPE oauth_provider RENAME TO oauth_provider_old;
CREATE TYPE oauth_provider AS ENUM ('google', 'github');
ALTER TABLE oauth_accounts
    ALTER COLUMN provider TYPE oauth_provider USING provider::text::oauth_provider;
DROP TYPE oauth_provider_old;
