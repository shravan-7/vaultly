# ADR 082 — Passkeys

**Status:** Accepted
**Date:** 2026-12-22
**Context:** API Service / Web
**Builds on:** ADR-049 (TOTP), ADR-050 (email codes), ADR-051 (re-verification), ADR-052 (mandatory two-factor), ADR-027 (lockout), ADR-072 (single sign-on required)

## Context

A code from an app or an email can be phished: a page that looks like Vaultly asks for it and
uses it at once. A passkey (WebAuthn) can't be, because the browser signs only for the site the
passkey was made for. Slice 12.2 adds them as a second factor and as a sign-in of their own.

## Decision

1. **One kind of passkey, two uses.**
   - Every passkey is discoverable and is made with the device's PIN or biometric checked.
   - *Alone:* "Sign in with a passkey" asks for no email. The PIN or biometric is required, so
     the device and the check are two factors, and no second step follows.
   - *After a password (or Google, GitHub, single sign-on):* it answers the two-factor
     challenge like a code. The PIN or biometric is asked for but not required, since the first
     step was the other factor.

2. **It counts as a second factor.** `users.passkeys_enabled` sits beside `totp_enabled` and
   `email_otp_enabled`, kept by the transactions that add and remove passkeys. So everything
   built on those holds: the owner and admin gate, "the last factor stays", backup codes with
   the first factor, the members' 2FA badge, and the operator's and admin's reset, which
   deletes the passkeys.

3. **Adding and removing need a recent re-verification**, end every session and email the
   owner. A passkey is a lasting way in, so an open session alone mustn't be able to add one.
   The email points at the list of passkeys.

   **A new password holds them all.** Someone who knew the old one may have added a passkey. After
   a change or a reset, no passkey signs in alone until it has been the second step after the new
   password itself (not after Google, GitHub or single sign-on, which don't prove it). A sign-in
   that was waiting for its second step when the password changed ends too. We don't delete the
   passkeys: then anyone who can read the person's email could take off their second factor with
   a password reset. A CLI sign-in approved before the change and not collected yet ends too
   (ADR-066).

4. **Confirming with a passkey gives a code.** Re-verification, turning a factor off and new
   backup codes already take "a code". A passkey check, with the PIN or biometric, returns a
   random code that works once, for two minutes, for that account, and only to confirm. It
   can't sign in. A held passkey (decision 3) can't confirm either: with a stolen session it could
   otherwise add a passkey that isn't held. Someone who can't use a password, because single
   sign-on is required, confirms with another factor or a backup code.

5. **The lockout doesn't stop a passkey sign-in.** It exists to stop guessing (ADR-027), and a
   signature can't be guessed. This also means a stranger who keeps locking someone's password
   can't keep them out, unless the password has just changed: a held passkey needs it first
   (decision 3), and the lockout stops that. As the second step it does count, like a code:
   that challenge began with a password.

6. **Single sign-on, where required, refuses it** for a linked account, as it does a password.
   Disabled accounts are refused as always.

7. **What's checked.**
   - `go-webauthn/webauthn` does the WebAuthn checks: challenge, origin, relying party, flags
     and signature. The relying party is `APP_WEB_URL`'s host, and the only origin is
     `APP_WEB_URL`.
   - The challenge lives in Redis for 5 minutes under a hash of its token. It's taken with the
     first answer, right or wrong, and is bound to its purpose and account.
   - A use counter that goes back is refused: there may be a copy of the authenticator. Synced
     passkeys report no counter.
   - Attestation isn't asked for. It would tell us the authenticator's make, and we refuse none.
   - Every failure is the same error. The reason goes to the log.

8. **Stored in the clear.** The table holds public keys and names. A copy of it signs nobody
   in, so the master key isn't involved, nor its rotation.

## Consequences

- Passkeys belong to `APP_WEB_URL`'s host. Moving the instance to another host leaves them all
  unusable. People then sign in with their password and a backup code or another factor;
  whoever has neither needs a two-factor reset.
- Browsers offer passkeys only to a site with a host name, over HTTPS (or `localhost`). On an
  IP address the API answers 409 and the web app hides them.
- Rolling migration 000052 back deletes the passkeys. Someone with no other factor then signs
  in with only their password.
- An account may have 20 passkeys.
- The CLI signs in through the browser (ADR-066), so passkeys work there with nothing added.
- Not done: a passkey offered inside the email field (conditional UI), and accounts with no
  password or provider at all.
