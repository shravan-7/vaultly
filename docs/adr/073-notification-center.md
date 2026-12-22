# ADR 073 — Notification center, and email preferences per kind

**Status:** Accepted
**Date:** 2026-12-22
**Context:** API, worker, web, database (Slice 10.1)
**Amends:** ADR-043 (an invitation can also be accepted by its id)
**Builds on:** ADR-040 (account emails), ADR-045 (access requests), ADR-064 and ADR-071 (two-factor resets)

## Context

Vaultly told people things by email only: a request to review, a grant
ending, a secret expiring. An email is easy to miss, can't be turned off
when it's noise, and says nothing about what's still waiting. Role changes
told the person nothing at all.

## Decision

1. **One row per person per event**, in `notifications`, for seven kinds:
   `access_requested`, `access_decided`, `access_expiring` (ending within
   the hour, and ended), `secret_expiring`, `workspace_invited`,
   `role_changed` and `two_factor_reset`.
   - It's written in the same transaction as the event, so neither exists
     without the other. Emails still go out after the commit.
   - It goes to whoever the event's email goes to. Service accounts and
     deleted accounts get none.
   - `data` holds what the app shows and links to: names, dates, roles, a
     rejection's reason. It never holds a secret's value or label, since a
     notification outlives access to the vault, nor the message a requester
     wrote. The workspace's name is read from the workspace.
   - Who did it is stored as `actor_id` and read from their account when
     listed, so a deleted account is "Deleted user" here too (ADR-062).
2. **What's been dealt with is marked read for everyone.** Deciding or
   withdrawing a request settles it for every reviewer; accepting,
   canceling or resending an invitation settles the invitee's.
   - Either can also end as a side effect: a member leaves, a role changes, a
     vault is deleted. Those paths settle whatever in the workspace nobody
     can act on any more, in one statement.
   - Rejecting the request of someone who has left tells them nothing, by
     email either.
3. **They aren't history; the audit log is.** Leaving a workspace, or being
   removed, deletes that workspace's notifications; deleting an account
   deletes them all. The worker deletes the rest after 90 days, read or not,
   on `CRON_PURGE_SCHEDULE`.
4. **Each person chooses per kind whether it also comes by email.** Email is
   on until turned off, so upgrading changes nothing. The notification
   itself always comes.
   - **The two-factor reset email can't be turned off.** The reset signs the
     person out everywhere, so the app can't tell them, and that email is
     how someone who didn't ask for it finds out (ADR-064).
   - If the preferences can't be read, the email is sent.
   - Role changes, ownership transfers included, now have an email, on like
     the others.
   - Emails about the account itself (sign-in codes, password and address
     changes, new sign-ins) aren't notifications and stay as they are.
5. **An invitation can be accepted from the app.** Only the email holds the
   link's token (the database has its hash), so a notification can't carry
   it. `/invites/inspect` and `/invites/accept` therefore also take the
   invite's id.
   - An id isn't a secret: it works only for an account whose **verified**
     address is the invited one, which is what following the emailed link
     proves. For anyone else it's the same 404 as an unknown invite.
   - Only an account that exists, with that address verified, gets a
     notification. The inviter isn't told whether there is one.
6. **The bell polls one endpoint** once a minute: the newest notifications
   and the unread count, across every workspace. Slice 10.5 cuts the
   wait with server-sent events (ADR-077).

## Consequences

- A new kind needs a migration (the `CHECK`), an entry in
  `NotificationKinds()` and its text in the web app. An older web app shows
  an unknown kind as a plain line.
- A vault renamed later keeps its old name in notifications already sent.
- Someone who turns the invitation email off, or loses it, can still accept.
- Webhooks and chat (Slices 10.2 and 10.3) are per workspace and don't use
  these rows or preferences.
