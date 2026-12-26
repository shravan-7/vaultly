# Architecture decision records

Why Vaultly is built the way it is, one decision each, in the order they were made. A record isn't rewritten when a
later one changes it: the last column says so.

| | Decision | Changed since |
| ---: | --- | --- |
| 1 | [SQL Access Pattern: sqlc over GORM](001-sqlc-over-gorm.md) | |
| 2 | [Secret Encryption: Single JSONB Blob per Version](002-secret-encryption-single-blob.md) | |
| 3 | [Worker Architecture: Shared Codebase, Two Binaries](003-worker-shared-codebase.md) | |
| 4 | [Frontend Framework: Next.js 15 over Vite + React SPA](004-nextjs-15-over-vite.md) | |
| 5 | [Free Plan: No Credit Card Required](005-free-plan-no-credit-card.md) | Superseded by ADR-056 (open source, no plans) |
| 6 | [Share Link Access: No Account Required + Optional Password](006-share-link-no-account-required.md) | |
| 7 | [Plan Limit Checking: Materialized View with 5-Minute Refresh](007-plan-limit-materialized-view.md) | Superseded by ADR-056 (open source, no plans) |
| 8 | [JWT Signing Algorithm: RS256 over HS256](008-jwt-rs256.md) | |
| 9 | [Router: Gin over Chi for the API Server](009-router-gin-over-chi.md) | Superseded by ADR-023 (2026-07-27) |
| 10 | [Encryption: AES-256-GCM from Go stdlib](010-encryption-aes-256-gcm.md) | |
| 11 | [Consolidate opaque-token packages into one module](011-opaque-token-module.md) | |
| 12 | [Deepen the web session into one owning module](012-web-session-module.md) | |
| 13 | [Segregate the UserRepository into deep, narrow stores](013-user-repository-segregation.md) | |
| 14 | [Extract a real JWT seam (consumer-side token ports)](014-jwt-seam.md) | |
| 15 | [Own the refresh-cookie policy (internal/api/cookie)](015-refresh-cookie-module.md) | Revised 2026-07-27 |
| 16 | [Handler-layer error resolver (internal/api/httperr)](016-handler-error-resolver.md) | Revised 2026-07-27 |
| 17 | [Atomic refresh-token rotation (the Transactor seam)](017-atomic-refresh-rotation.md) | |
| 18 | [Password Hashing: Argon2id over bcrypt](018-argon2id-password-hashing.md) | |
| 19 | [Transactional password reset (the Transactor seam, second site)](019-transactional-password-reset.md) | |
| 20 | [Session IP persistence + trusted proxies](020-session-ip-trusted-proxies.md) | Revised 2026-07-27 |
| 21 | [Domain model: stop leaking sqlc types through service and handler](021-domain-types.md) | |
| 22 | [Env loading via caarlos0/env, not viper](022-env-loader-caarlos0-env.md) | |
| 23 | [Router: Chi over Gin for the API Server](023-router-chi-over-gin.md) | |
| 24 | [Access-token revocation (jti denylist + per-user cutoff)](024-access-token-revocation.md) | |
| 25 | [One "end all sessions" primitive (SessionRevoker)](025-session-revoker.md) | |
| 26 | [Wire Redis; rate-limit the auth endpoints](026-redis-rate-limiting.md) | |
| 27 | [Per-account failed-login lockout](027-failed-login-lockout.md) | |
| 28 | [Per-user rate limit on authenticated endpoints](028-per-user-plan-rate-limit.md) | |
| 29 | [Wire the worker; scheduled purge of expired auth tokens](029-worker-token-purge.md) | |
| 30 | [Owner-only workspaces and the X-Workspace-ID check](030-owner-only-workspaces.md) | §1–2 superseded by ADR-041 (workspace memberships |
| 31 | [Workspace-scoped vaults](031-workspace-scoped-vaults.md) | |
| 32 | [Secret storage, versioning and reveal](032-secret-storage-and-reveal.md) | |
| 33 | [Version history: copy-on-restore, mutable labels](033-version-history-copy-on-restore.md) | |
| 34 | [Secret expiry: effective status plus a daily job](034-secret-expiry-effective-status.md) | |
| 35 | [Append-only audit log, recorded with the change](035-append-only-audit-log.md) | Amended by ADR-076 |
| 36 | [Share links: bound unlocks, atomic views, snapshot versions](036-share-link-unlock-and-views.md) | §2, §4 and §9 amended by ADR-055 |
| 37 | [A short grace window for concurrent refreshes](037-refresh-reuse-grace-window.md) | |
| 38 | [Bind each ciphertext to its version, not just its secret](038-version-bound-encryption.md) | Amends ADR-032 §2 |
| 39 | [The database enforces version history](039-database-enforced-version-history.md) | |
| 40 | [Email delivery: sealed outbox, worker dispatch, Resend and Mailpit](040-email-delivery.md) | |
| 41 | [Workspace memberships](041-workspace-memberships.md) | Supersedes ADR-030 §1–2 |
| 42 | [Workspace role permissions](042-workspace-role-permissions.md) | |
| 43 | [Workspace invitations](043-workspace-invitations.md) | Amended by ADR-073 |
| 44 | [Vault access grants](044-vault-access-grants.md) | |
| 45 | [Access requests](045-access-requests.md) | |
| 46 | [Grant expiry](046-grant-expiry.md) | |
| 47 | [Access review](047-access-review.md) | |
| 48 | [A verified email is required to use workspaces](048-verified-email-required.md) | |
| 49 | [TOTP two-factor authentication](049-totp-two-factor.md) | |
| 50 | [Email codes as a second factor](050-email-two-factor-codes.md) | |
| 51 | [Re-verification for sensitive actions](051-reverification.md) | |
| 52 | [Two-factor is mandatory for owners and admins](052-mandatory-two-factor.md) | |
| 53 | [Sign in with Google](053-google-sign-in.md) | Amended by ADR-072 |
| 54 | [Sign in with GitHub, and re-verifying without a password](054-github-sign-in.md) | |
| 55 | [Share links: custom expiry, a lifetime unlock cap, and who shared it](055-share-link-options.md) | |
| 56 | [Open source under AGPL-3.0, self-hosted first](056-open-source-self-hosted.md) | |
| 57 | [The self-hosted Compose stack](057-self-hosted-compose-stack.md) | |
| 58 | [Master key rotation](058-master-key-rotation.md) | |
| 59 | [The trash purge](059-trash-purge.md) | |
| 60 | [Vault export](060-vault-export.md) | |
| 61 | [Releases](061-releases.md) | |
| 62 | [Account self-service and deletion as a tombstone](062-account-self-service.md) | |
| 63 | [Active sessions and new-browser notices](063-active-sessions.md) | |
| 64 | [The instance audit log, and two-factor recovery by the operator](064-instance-audit-log-and-two-factor-recovery.md) | |
| 65 | [Service accounts and tokens](065-service-accounts.md) | |
| 66 | [The CLI and its browser sign-in](066-cli-and-device-login.md) | |
| 67 | [CI integrations: a GitHub Action over the CLI, and recipes](067-ci-integrations.md) | |
| 68 | [The API stability policy](068-api-stability-policy.md) | |
| 69 | [Secure notes and custom fields](069-secure-notes-and-custom-fields.md) | |
| 70 | [Importing secrets](070-importing-secrets.md) | |
| 71 | [Instance administration](071-instance-administration.md) | |
| 72 | [Sign in with any OpenID Connect provider, and single sign-on required](072-generic-oidc-and-sso-required.md) | |
| 73 | [Notification center, and email preferences per kind](073-notification-center.md) | |
| 74 | [Webhooks: an outbox on the audit log, signed, kept off the private network](074-webhooks.md) | |
| 75 | [Chat notifications are a webhook format](075-chat-webhooks.md) | |
| 76 | [Audit streaming and retention: one queue, one door](076-audit-streaming-and-retention.md) | |
| 77 | [Live updates: say what kind of thing changed, over server-sent events](077-live-updates.md) | |
| 78 | [Metrics on an address of their own, traces when asked for](078-metrics-and-tracing.md) | |
| 79 | [Backup and restore](079-backup-and-restore.md) | |
| 80 | [Kubernetes](080-kubernetes.md) | |
| 81 | [External key providers](081-external-key-providers.md) | |
| 82 | [Passkeys](082-passkeys.md) | |
| 83 | [Workspace IP allowlists](083-workspace-ip-allowlist.md) | |
| 84 | [Fuzzing, tested upgrades and the promise of 1.0](084-assurance.md) | |
| 85 | [Deleted vaults and workspaces](085-vault-and-workspace-trash.md) | |
| 86 | [Values in use: one field, the clipboard, idle sessions, share links](086-values-in-use.md) | |
| 87 | [Joining and leaving](087-joining-and-leaving.md) | |
| 88 | [Moving, copying and changing many secrets](088-moving-and-bulk-changes.md) | |
| 89 | [Rotation reminders and secret health](089-rotation-and-health.md) | |
| 90 | [Groups](090-groups.md) | |
| 91 | [One-time codes, favorites and recently opened](091-one-time-codes-and-favorites.md) | |
| 92 | [Asking for a secret](092-asking-for-secrets.md) | |
| 93 | [A dashboard to act from](093-dashboard.md) | |
| 94 | [Activity, and what comes next](094-activity-and-what-comes-next.md) | |
| 95 | [What stands out](095-what-stands-out.md) | |
| 96 | [Every secret in one list, and vaults that say what they hold](096-a-list-of-secrets-and-of-vaults.md) | |
| 97 | [Giving several people several vaults at once](097-granting-several-at-once.md) | |
| 98 | [Deleting from the trash for good](098-deleting-from-the-trash.md) | |
| 99 | [What a disabled account left behind stops too](099-what-a-disabled-account-left.md) | |
| 100 | [Handing over a workspace whose owner is gone](100-workspace-without-owner.md) | |
| 101 | [A sidebar with the vaults in it, and tabs for the rest](101-the-app-shell.md) | |
| 102 | [One blue on white, open sections, and no vault colors](102-daylight-design.md) | |
| 103 | [What isn't secret shows before the secret is opened](103-outline-of-a-secret.md) | |
| 104 | [The web app is files, built by Vite, not a Next.js server](104-the-web-app-as-files.md) | Supersedes 004 |
| 105 | [What one request, or a crowd of them, may take](105-what-one-request-may-take.md) | |
| 106 | [What goes before 1.0 promises to keep it](106-last-removals-before-1-0.md) | |
