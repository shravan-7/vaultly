# ADR 043 — Workspace invitations

**Status:** Accepted (amended by ADR-073: an invitation can also be accepted by its id, by an account with the invited address verified)
**Date:** 2026-12-07
**Context:** API Service / Worker / Web / Database

## Context

People join a workspace only by invitation (PRD §6: "invite link only; a
signed token tied to a specific email address, 48-hour expiry,
single-use"). Memberships (ADR-041), permissions (ADR-042) and email
delivery (ADR-040) were in place; Slice 2.5 connects them.

## Decision

1. **`workspace_invites` rows are never deleted** (migration 000019).
   - Each row holds the address, the role, the token's SHA-256, the
     inviter, the expiry, and `accepted_at`/`accepted_by` or `revoked_at`.
   - A partial unique index allows one *open* invite per address per
     workspace ("open": neither accepted nor revoked, expired or not).
   - CHECKs refuse `owner` invites, and refuse an invite that is both
     accepted and revoked.

2. **Tokens are opaque 32-byte tokens hashed with SHA-256 (ADR-011), not
   bcrypt.** MILESTONES.md said bcrypt. The token is high-entropy, so bcrypt
   adds nothing, and it would make lookup by hash impossible. SECURITY.md
   §3.4 is corrected.

3. **Who invites, and as what.**
   - Inviting needs `manage_members` (owner and admin, added to the ADR-042
     matrix).
   - The role being granted must be one the inviter may assign:
     `WorkspaceRole.CanAssign`. The owner can grant admin, member or viewer;
     an admin can grant member or viewer; nobody grants owner.
   - The inviter must have a verified email.
   - Inviting an existing member is 409. So is inviting an address that
     already has a valid open invite: resend that one instead. An *expired*
     open invite is revoked and replaced.

4. **Resend and cancel.**
   - Resending rotates the token and expiry, so the old link dies.
   - Cancelling sets `revoked_at`.
   - Both need the same rights as inviting for that invite's role.

5. **The invitee's side** (`POST /invites/inspect`, `POST /invites/accept`)
   requires sign-in, and the token travels in the body, never in a path the
   access log sees.
   - Inspect shows the workspace, the inviter, the role, the expiry and a
     masked address, plus whether it's for the signed-in account.
   - Accept requires all of these:
     - the signed-in address equals the invited one (case-insensitive);
     - that address is verified;
     - the caller isn't already a member;
     - the invite is open and unexpired.
   - A conditional UPDATE marks the invite accepted, matching the token's
     *current* hash, so of two racing accepts one wins. A link read just
     before a resend can't win either.
   - The membership row (with `invited_by`) and the `member.joined` audit
     record are written in the same transaction. A concurrent add of the
     same person answers 409, not 500.

6. **A dead link says only that.** A link that was used, canceled,
   replaced, expired, made up, or points at a deleted workspace is one 404.
   It doesn't say which.

7. **The email** goes through the sealed outbox (ADR-040). The link is
   `APP_WEB_URL/invite#token=…`, with the token in the fragment.
   - Unlike account emails, an invitation shows user-written text: the
     workspace name and the inviter's name and address. The inviter is a
     verified member.
   - Names are capped at 64 characters and flattened to one line. The HTML
     is escaped, and the subject is fixed.
   - Each workspace may send 20 invite emails an hour, and each person 30
     across all their workspaces, so a second workspace doesn't buy more
     email. Resends count; the next one is 429.
   - The budget is spent only after every other check passes, so refused
     duplicates cost nothing.
   - If the counter is unreachable, emails go out: the per-user API rate
     limit still bounds them, and only verified members can send.

8. **Audit.**
   - `member.invited`, `member.invite_resent` and `member.invite_canceled`
     record the address and role (resource `invite`).
   - `member.joined` records the role and who invited them (resource
     `member`).
   - Each is written in the same transaction as the change.
   - The email is queued *after* the commit, so no email ever links to a
     rolled-back invite. If queueing fails, the caller gets an error saying
     the invite was saved, and resending it is safe.

9. **Web.**
   - Settings → Members gets an invite form. Its role picker offers only the
     roles the caller may grant, and it is disabled until the caller's email
     is verified. The open invites are listed with Resend and Cancel.
   - `/invite` keeps the token in the tab's session storage, so it survives
     a detour through sign-up and sign-in (`?next=/invite`, limited to
     same-site paths).
   - The page explains each state: signed out, wrong account, unverified, a
     dead link, or ready to accept.

## Consequences

- The free plan's 5-member cap is plan enforcement (Milestone 6).
- An invitee needs an account with exactly the invited address. Inviting a
  different address means a new invite.

## References

- MILESTONES.md Slice 2.5 (#91); PRD §6; SECURITY.md §3.4
- Migration `000019_workspace_invites`
- Code: `internal/service/invite.go`, `internal/repository/postgres/invite_store.go`,
  `internal/api/handler/invite.go`, `internal/mail/outbox.go`
- Web: `components/workspaces/invite-members.tsx`, `components/workspaces/invite-view.tsx`
