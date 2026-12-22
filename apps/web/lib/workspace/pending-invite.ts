import type { InviteRef } from "@/services/workspaces";

/**
 * The invite waiting to be accepted in this tab: it outlives a detour
 * through sign-in or sign-up, and carries an invite from a notification to
 * the invite page. Stored as the link's token, or "id:<uuid>" for one named
 * by its id (Slice 10.1); a token is hex, so the two can't be confused.
 */
const PENDING_INVITE_KEY = "vaultly-pending-invite";
const ID_PREFIX = "id:";

export const readPendingInvite = () => sessionStorage.getItem(PENDING_INVITE_KEY) ?? "";
export const storePendingInvite = (stored: string) =>
  sessionStorage.setItem(PENDING_INVITE_KEY, stored);
export const storePendingInviteId = (id: string) => storePendingInvite(ID_PREFIX + id);
export const clearPendingInvite = () => sessionStorage.removeItem(PENDING_INVITE_KEY);

/** What to send the API for a stored invite. */
export function pendingInviteRef(stored: string): InviteRef {
  return stored.startsWith(ID_PREFIX)
    ? { inviteId: stored.slice(ID_PREFIX.length) }
    : { token: stored };
}
