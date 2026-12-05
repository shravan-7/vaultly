# ADR 027 — Per-account failed-login lockout

**Status:** Accepted
**Date:** 2026-12-05
**Context:** API Service

## Context

ADR-026 limits each client IP to 10 auth requests a minute. That stops one
machine guessing quickly, but not many machines guessing one account's
password: a botnet gets 10 guesses per IP per minute. The threat model
(SECURITY.md §1) lists "brute-force lockouts" as a control, and API_SPEC
already documents `401 account_locked` ("Too many failed attempts; locked for
15 min") on login. Nothing implemented it.

## Decision

1. **`service.LoginGuard` owns the policy, called from `UserService.Login`.**
   After `LOGIN_MAX_FAILED_ATTEMPTS` (default 5, matching the PRD's OTP policy)
   failures, the email is locked for `LOGIN_LOCKOUT_MINUTES` (default 15).

2. **Check before the password.** A locked email is refused without hashing
   the password, so guesses during a lock reveal nothing and aren't counted
   (the lock doesn't extend itself).

3. **Key on the email, not the user.** Failures for unknown emails are counted
   and locked identically, so the lockout can't reveal which emails have
   accounts (SECURITY.md §3.6). The key is SHA-256 of the lowercased, trimmed
   email: case and whitespace can't reset it, and Redis holds no addresses.

4. **The lock runs from the last failure.** Each failure sets the counter's
   TTL to the lockout duration (`INCR` + `EXPIRE` in one `MULTI`), so reaching
   the limit locks for the full duration. A successful sign-in deletes the
   counter, so occasional typos never add up.

5. **Storage behind a narrow port.** `service.LoginThrottle` (counts only)
   has a Redis adapter (`ratelimit.RedisLoginThrottle`, shared across
   instances) and an in-memory mock for unit tests.

6. **Fail open.** If Redis errors, the guard logs and lets the attempt
   proceed. The per-IP limit keeps its in-process fallback (ADR-026), so an
   outage weakens protection but doesn't remove it, and sign-in stays up.

## Consequences

- Distributed guessing against one account gets 5 tries per 15 minutes.
- **Lockout as denial of service:** anyone who knows a victim's email can keep
  them locked out by failing on purpose. Accepted, as is standard:
  - the lock always expires;
  - password reset still works while locked (and ends all sessions,
    ADR-025);
  - the per-IP limit slows a single attacker.

  A future improvement is to exempt known devices or require a CAPTCHA
  instead of locking.
- The web sign-in page already handles `account_locked`.

## References

- ADR-026 (per-IP limit), ADR-025 (session revocation on reset)
- SECURITY.md §3.6–3.7; API_SPEC `POST /auth/login`
- Code: `internal/service/login_guard.go`, `internal/ratelimit/login.go`
