import { formatDateTime } from "@/lib/format";
import type { AuditEntry } from "@/types";
import { actionLabel, describeEntry } from "./describe";

type Meta = Record<string, unknown>;
const text = (m: Meta, key: string, otherwise = "someone") =>
  typeof m[key] === "string" && m[key] !== "" ? (m[key] as string) : otherwise;
const until = (m: Meta) =>
  typeof m["expiresAt"] === "string" ? `until ${formatDateTime(m["expiresAt"])}` : "for good";
const who = (m: Meta) => text(m, "email");

/** What's said before and after the thing it was done to; only the first, if it names none. */
type Words = [before: string, after?: string];

/**
 * What an entry's actor did, after their name. `{it}` is what they did it to.
 * Words with a value from the entry in them are given in two parts, never
 * searched for `{it}`: people choose names, and one could hold it.
 */
const DID: Record<string, string | ((m: Meta) => Words)> = {
  "secret.created": "stored {it}",
  "secret.updated": (m) => (m["valuesChanged"] ? ["gave ", " new values"] : ["edited ", ""]),
  "secret.viewed": "opened {it}",
  "secret.deleted": "moved {it} to the trash",
  "secret.restored": "took {it} out of the trash",
  "secret.expired": "marked {it} expired",
  "secret.purged": "deleted {it} for good",
  "secret.version_viewed": "opened an old version of {it}",
  "secret.version_restored": "went back to an old version of {it}",
  "secret.version_labeled": "labeled a version of {it}",
  "secret.versions_compared": "compared versions of {it}",
  "secret.expiry_warned": "warned that {it} expires soon",
  "secret.expiry_extended": "extended {it}",
  "secret.marked_changed": "marked {it} as changed",
  "secret.rotation_due": "reminded people to change {it}",
  "secret.health_checked": "ran a health check",
  "secret.moved": "moved {it} here",
  "secret.copied": "copied {it}",
  "secret_request.created": "asked for {it} with a link",
  "secret_request.answered": "sent {it}",
  "secret_request.withdrawn": "withdrew the link asking for {it}",
  "share_link.created": "made a share link to {it}",
  "share_link.viewed": "opened {it} with a share link",
  "share_link.revoked": "ended a share link to {it}",
  "share_link.unlocked": "gave the right password for {it}",
  "share_link.unlock_failed": "gave a wrong password for {it}",
  "vault.created": "made the vault {it}",
  "vault.updated": "edited the vault {it}",
  "vault.deleted": "moved the vault {it} to the trash",
  "vault.restored": "took the vault {it} out of the trash",
  "vault.purged": "deleted the vault {it} for good",
  "vault.exported": "exported the vault {it}",
  "vault.export_built": "made the export file of {it}",
  "vault.imported": "imported into {it}",
  "vault.access_granted": (m) => [`let ${who(m)} open `, ` ${until(m)}`],
  "vault.access_changed": (m) => [`let ${who(m)} open `, ` ${until(m)}`],
  "vault.access_revoked": (m) => [`ended ${who(m)}'s access to `, ``],
  "vault.access_expired": (m) => [`ended ${who(m)}'s access to `, `, as its time was up`],
  "vault.access_exported": "exported who can open what",
  "access.requested": "asked to open {it}",
  "access.approved": (m) => [`approved ${who(m)}'s request to open `, `, ${until(m)}`],
  "access.rejected": (m) => [`turned down ${who(m)}'s request to open `, ``],
  "access.withdrawn": "withdrew a request to open {it}",
  "workspace.created": "made the workspace {it}",
  "workspace.renamed": "renamed the workspace to {it}",
  "workspace.deleted": "deleted the workspace {it}",
  "workspace.restored": "restored the workspace {it}",
  "workspace.ownership_transferred": (m) => [`made ${text(m, "toEmail")} the owner of `, ``],
  "workspace.ip_allowlist_changed": "changed where {it} can be used from",
  "member.invited": (m) => [`invited `, ` as ${text(m, "role", "member")}`],
  "member.invite_resent": "sent {it} the invitation again",
  "member.invite_canceled": "canceled the invitation of {it}",
  "member.joined": (m) => [`joined as ${text(m, "role", "member")}`],
  "member.role_changed": (m) => [`made `, ` ${text(m, "to", "member")}`],
  "member.removed": "removed {it}",
  "member.left": "left the workspace",
  "user.name_changed": "changed their name",
  "user.email_changed": "changed their email",
  "user.password_changed": "changed their password",
  "user.two_factor_reset": "reset the two-factor sign-in of {it}",
  "user.deleted": "deleted their account",
  "group.created": "made the group {it}",
  "group.renamed": "renamed a group to {it}",
  "group.member_added": (m) => [`added ${who(m)} to the group `, ``],
  "group.member_removed": (m) => [`took ${who(m)} out of the group `, ``],
  "group.vault_added": (m) => [`opened the vault ${text(m, "vaultName", "")} to the group `, ``],
  "group.vault_removed": (m) => [`closed the vault ${text(m, "vaultName", "")} to the group `, ``],
  "group.deleted": "deleted the group {it}",
  "service_account.created": "made the service account {it}",
  "service_account.renamed": "renamed a service account to {it}",
  "service_account.role_changed": (m) => [`made `, ` ${text(m, "to", "reader")}`],
  "service_account.deleted": "deleted the service account {it}",
  "service_account.token_created": "made a token for {it}",
  "service_account.token_revoked": "ended a token of {it}",
  "webhook.created": "made the webhook {it}",
  "webhook.updated": "edited the webhook {it}",
  "webhook.deleted": "deleted the webhook {it}",
  "webhook.secret_rotated": "gave the webhook {it} a new signing secret",
  "webhook.disabled": "turned off the webhook {it}",
};

/** Entries whose sentence already says all that describeEntry would. */
const SAID = new Set([
  "secret.created",
  "secret.expired",
  "secret.purged",
  "secret.restored",
  "vault.access_granted",
  "vault.access_changed",
  "vault.access_revoked",
  "vault.access_expired",
  "access.requested",
  "access.approved",
  "access.withdrawn",
  "workspace.ownership_transferred",
  "member.invited",
  "member.invite_resent",
  "member.invite_canceled",
  "member.joined",
  "group.member_added",
  "group.member_removed",
  "group.vault_added",
  "group.vault_removed",
  "user.password_changed",
  "user.two_factor_reset",
]);

export interface Sentence {
  before: string;
  /** Whether what it was done to goes between the two. */
  names: boolean;
  after: string;
  /** What else is worth a line, or "". */
  detail: string;
}

/** An entry in words, to follow its actor's name. */
export function sentence(e: AuditEntry): Sentence {
  const did = DID[e.action];
  // An action this version doesn't know yet still says what it is.
  const [before, after] = !did
    ? [`${actionLabel(e.action)}: `, ""]
    : typeof did === "string"
      ? (did.split("{it}") as Words)
      : did(e.metadata);
  return {
    before: before.trim(),
    names: after !== undefined,
    after: after ?? "",
    detail: SAID.has(e.action) ? "" : describeEntry(e).replace(/^opened /, ""),
  };
}

/** Plain words for the kinds of thing in the log. */
export const KINDS: Record<string, string> = {
  secret: "Secrets",
  secret_request: "Links asking for a secret",
  share_link: "Share links",
  vault: "Vaults",
  workspace: "The workspace",
  invite: "Invitations",
  member: "Members",
  access_request: "Access requests",
  vault_access: "Access to vaults",
  group: "Groups",
  service_account: "Service accounts",
  webhook: "Webhooks",
};
