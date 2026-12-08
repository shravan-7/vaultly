# ADR 049 — TOTP two-factor authentication

**Status:** Accepted
**Date:** 2026-12-08
**Context:** API Service / Web
**Builds on:** ADR-024/025 (token revocation, sign out everywhere), ADR-027 (login lockout), ADR-040 (email)

## Context

A password is the only thing between an attacker and a team's secrets.
Slice 4.2 adds an authenticator app as a second sign-in step.

## Decision

1. **Standard TOTP** (RFC 6238: SHA-1, 6 digits, 30 seconds), using
   `pquerna/otp`, so every authenticator app works. The step before and
   after the current one are accepted, for drifting clocks.

2. **The secret is sealed** (AES-256-GCM under the master key). Its AAD
   binds it to its purpose and its user (`vaultly/totp/v1/<userId>`), so a
   ciphertext can't be moved to another account or used as another secret.
   - Setup keeps a new secret **pending** (`totp_pending_secret_enc`) until
     a code confirms it, so starting setup never breaks a working
     authenticator.

3. **No replay.** `totp_last_step` records the last accepted 30-second
   step. A code is accepted only if its step is later, by a guarded update.
   Two requests with the same code can't both win.

4. **Sign-in becomes two steps.**
   - A correct password for an account with TOTP on returns `mfaRequired`
     and a challenge token, not a session.
   - The challenge lives in Redis for 5 minutes, stored only as a SHA-256
     hash. It accepts 5 codes, and only the request that consumes it gets
     the session.
   - Wrong codes also count toward the account's sign-in lockout (ADR-027),
     so the second step can't be guessed faster than the password.
   - For a two-factor account, the password step does not clear the lockout
     count; only a completed sign-in does. Otherwise, someone with the
     password could fetch fresh challenges forever and never lock the
     account.
   - Turning two-factor off and regenerating codes count each wrong
     password-and-code attempt the same way.
   - With the default limit of 5, a sign-in gets 4 wrong codes before the
     account locks (the password step counts as one attempt). The
     5-per-challenge cap still bounds a challenge where the lockout limit is
     set higher.

5. **Backup codes:** 10 per account, single-use.
   - Each is 80 random bits (16 Crockford base32 characters, typed as
     `xxxx-xxxx-xxxx-xxxx`) and stored as a SHA-256 hash, looked up directly.
   - The issue proposed bcrypt. Bcrypt makes sense for short, guessable
     values. For 80-bit random codes, a fast hash is already beyond offline
     guessing, just as for the app's other high-entropy tokens. It also
     avoids comparing a code against every stored hash.

6. **Turning it on or off ends every session** (ADR-025), and the account is
   emailed ("wasn't you? reset your password"). The client that made the
   change gets a fresh session in the response.
   - Access tokens carry second-precision `iat`, and a token minted in the
     same second as the cut-off reads as revoked (fail closed).
   - So the handler mints that session in the next second: a sub-second
     wait on a rare action.

7. **Turning it off or regenerating codes needs the password and a code**
   (or a backup code), so a stolen session alone can't remove the second
   factor.

## Consequences

- The web sign-in page has a second step: an app code, or "use a backup
  code instead". Settings → Security sets it up with a QR code, drawn in the
  browser by `qrcode`. The `otpauth://` URI never leaves the page.
- Email codes (4.3) plug into the same challenge and `POST /auth/2fa/verify`.
