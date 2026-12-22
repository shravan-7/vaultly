-- Generic OpenID Connect sign-in (Slice 9.4, ADR-072): links to the
-- operator's provider are kept as provider 'oidc'.
ALTER TYPE oauth_provider ADD VALUE IF NOT EXISTS 'oidc';
