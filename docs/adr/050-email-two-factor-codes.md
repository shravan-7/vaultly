# ADR 050 — Email codes as a second factor

**Status:** Accepted
**Date:** 2026-12-08
**Context:** API Service / Web
**Builds on:** ADR-049 (TOTP two-factor), ADR-040 (email), ADR-027 (lockout)

## Context

Not everyone has an authenticator app. Slice 4.3 adds a 6-digit code sent
by email as an alternative (or a second) second factor.

Email is a weaker factor than an app: whoever controls the inbox has both
the password reset and the code. It still stops someone holding only the
password, which is the common case.

## Decision

1. **The same challenge, the same verify.**
   - A password sign-in for an account with any second factor returns the
     challenge from ADR-049, listing the account's methods.
   - `POST /auth/2fa/email/send` emails a code for it. Sending doesn't count
     as an attempt.
   - The code is entered in the same `POST /auth/2fa/verify`. A 6-digit code
     is tried against the authenticator first, then against the email code.
   - Backup codes work for either method.

2. **Codes:** 6 digits from a CSPRNG.
   - Each is kept in Redis for 10 minutes as a SHA-256 hash bound to the
     user and its purpose (sign-in, setup or confirming a change). A sign-in
     code therefore can't turn email codes on, for instance.
   - A new code replaces the last, and spending one is an atomic
     compare-and-delete.
   - A slow hash (the issue suggested bcrypt) would add nothing for a 6-digit
     code. Its safety comes from expiry, single use and the lockout.

3. **Limits:**
   - One send a minute per purpose. Turning codes on and then signing in on
     another device mustn't wait on each other.
   - 5 sends an hour in all.
   - 5 wrong codes in a row lock email codes for 15 minutes. This uses the
     existing `users.email_otp_attempts` and `email_otp_locked_until`. A
     failure is counted outside the transaction that rolled back on it.
   - Wrong codes also count toward the sign-in lockout (ADR-027, ADR-049),
     which usually trips first.

4. **Backup codes belong to two-factor, not to one method.** Turning on the
   first factor issues them, and turning off the last removes them.
   - With email codes on, turning on the authenticator keeps the existing
     codes, and vice versa.

5. **Turning email codes on or off** works like TOTP:
   - on: the password, then a code emailed to the account;
   - off: the password and a code from any method;
   - either way, every session ends and a notice is emailed.

6. **The email** shows the code and how long it works. Its subject is fixed
   and carries no code, so it can't be read from a locked phone screen. Its
   link is the way out if it wasn't you: a password reset.

## Consequences

- An account can hold both methods. The sign-in step offers "Email me a
  code" when email codes are on.
- Settings → Security lists the two methods with their own on/off controls,
  and one shared set of backup codes.
