import { formatDateTime } from "@/lib/format";
import type { AuditEntry } from "@/types";

/** Why a share link was revoked when it wasn't revoked by hand (Slice 2.6). */
/** Where an import came from (Slice 9.1). */
const IMPORT_SOURCES: Record<string, string> = {
  env: "a .env file",
  bitwarden: "a Bitwarden export",
  "1password": "a 1Password export",
  csv: "a CSV",
};

const REVOKE_REASON: Record<string, string> = {
  member_removed: "its creator was removed",
  member_left: "its creator left",
  vault_access_revoked: "its creator lost access to the vault",
  role_changed: "its creator's new role can't open the vault",
  vault_access_expired: "its creator's access to the vault expired",
  account_deleted: "its creator deleted their account",
};

/** "share_link.viewed" -> "Share link viewed", for people; the code is in the title. */
export function actionLabel(action: string): string {
  const words = action.replace(/[._]/g, " ").replace(/\bip\b/, "IP");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** "until 14 Dec 2026, 10:00" for a grant's expiry, or "permanently". */
function grantDuration(expiresAt: string | undefined): string {
  return expiresAt ? `until ${formatDateTime(expiresAt)}` : "permanently";
}

/**
 * Plain-language details for an entry, from its metadata. Metadata never
 * holds secret values; this only reads what the API puts there.
 */
export function describeEntry(e: AuditEntry): string {
  const m = e.metadata;
  const num = (k: string) => (typeof m[k] === "number" ? (m[k] as number) : undefined);
  const str = (k: string) => (typeof m[k] === "string" ? (m[k] as string) : undefined);
  const list = (k: string) =>
    Array.isArray(m[k]) ? (m[k] as unknown[]).filter((x) => typeof x === "string") : [];

  switch (e.action) {
    case "secret.created":
      return `v${num("version") ?? 1} stored`;
    case "secret.updated": {
      const parts: string[] = [];
      if (m["valuesChanged"]) parts.push(`values → v${num("version")}`);
      const changed = list("changed");
      if (changed.length > 0) parts.push(changed.join(", "));
      return parts.join(" · ") || "no change";
    }
    case "secret.viewed":
      // A service account may read one field (Slice 8.1).
      return str("field")
        ? `opened v${num("version")} · ${str("field")} only`
        : `opened v${num("version")}`;
    case "secret.version_viewed":
      return `opened v${num("version")}`;
    case "secret.version_restored":
      return `v${num("restoredVersion")} restored as v${num("version")}`;
    case "secret.version_labeled":
      return str("versionLabel")
        ? `v${num("version")} labeled “${str("versionLabel")}”`
        : `v${num("version")} label cleared`;
    case "secret.deleted": {
      const revoked = num("revokedShareLinks");
      return revoked
        ? `moved to trash · ${revoked} share link${revoked === 1 ? "" : "s"} revoked`
        : "";
    }
    case "secret.expired":
      return "expiry date passed";
    case "secret.purged":
      return e.actorId ? "deleted from the trash by hand" : "after its time in the trash";
    case "secret.restored":
      return `out of the trash (${str("status") ?? "active"})`;
    case "vault.updated": {
      const changed = list("changed");
      return str("from") ? `renamed from “${str("from")}”` : changed.join(", ");
    }
    case "secret.health_checked":
      return `${num("checked") ?? 0} secrets checked, ${num("found") ?? 0} worth changing`;
    case "secret.rotation_due":
      return `${num("recipients") ?? 0} reminded to change it`;
    case "secret.moved": {
      const revoked = num("revokedShareLinks");
      return revoked
        ? `from another vault · ${revoked} share link${revoked === 1 ? "" : "s"} revoked`
        : "from another vault";
    }
    case "secret.copied":
      return `v${num("version")} copied to a new secret`;
    case "secret.marked_changed":
      return `off the list of what ${str("email") ?? "someone"} knows`;
    case "vault.export_built": {
      const count = num("secretCount") ?? 0;
      return `${count} secret${count === 1 ? "" : "s"}, as they were at this time`;
    }
    case "vault.exported":
      return str("format") === "env" ? "as a .env file" : "as an encrypted ZIP";
    case "vault.imported": {
      const skipped = num("skipped") ?? 0;
      const created = num("created") ?? 0;
      return `${created} secret${created === 1 ? "" : "s"} from ${IMPORT_SOURCES[str("format") ?? ""] ?? "a file"}${
        skipped ? ` · ${skipped} skipped` : ""
      }`;
    }
    case "vault.deleted":
    case "vault.restored":
    case "vault.purged":
      return `with ${num("secretCount") ?? 0} secrets`;
    case "share_link.created": {
      const views = num("maxViews");
      return `v${num("version")} · ${str("ttl")} · ${views ? `${views} views` : "unlimited views"}${
        m["passwordProtected"] ? " · password" : ""
      }`;
    }
    case "share_link.viewed": {
      const max = num("maxViews");
      return `view ${num("viewCount")}${max ? ` of ${max}` : ""} · v${num("version")}`;
    }
    case "share_link.unlocked":
      return "correct password";
    case "share_link.unlock_failed":
      return `wrong password (attempt ${num("attempt")})`;
    case "share_link.revoked": {
      const why = REVOKE_REASON[str("reason") ?? ""];
      return `after ${num("viewCount") ?? 0} views${why ? ` · ${why}` : ""}`;
    }
    case "workspace.ownership_transferred":
      return `owner ${str("fromEmail") ?? ""} → ${str("toEmail") ?? ""}`;
    case "workspace.ip_allowlist_changed": {
      const to = m["to"] as { people?: string[]; serviceAccounts?: string[] } | undefined;
      const ranges = (l?: string[]) => (l?.length ? l.join(", ") : "anywhere");
      return `people: ${ranges(to?.people)} · service accounts: ${ranges(to?.serviceAccounts)}`;
    }
    case "workspace.renamed":
      return `“${str("from")}” → “${str("to")}”`;
    case "member.invited":
    case "member.invite_resent":
    case "member.invite_canceled":
      return `${str("email") ?? ""} as ${str("role") ?? "member"}${
        Array.isArray(m.vaults) && m.vaults.length > 0 ? ` · opens ${m.vaults.join(", ")}` : ""
      }`;
    case "member.joined":
      return `as ${str("role") ?? "member"}`;
    case "member.role_changed": {
      const revoked = num("revokedShareLinks") ?? 0;
      return `${str("from")} → ${str("to")}${
        revoked ? ` · ${revoked} share link${revoked === 1 ? "" : "s"} revoked` : ""
      }`;
    }
    case "access.requested":
      return `${str("email") ?? "someone"} asked${str("message") ? `: “${str("message")}”` : ""}`;
    case "access.approved":
      return `${str("email") ?? "someone"} · ${grantDuration(str("expiresAt"))}`;
    case "access.rejected":
      return `${str("email") ?? "someone"}${str("reason") ? ` · rejected: “${str("reason")}”` : ""}`;
    case "access.withdrawn":
      return `${str("email") ?? "someone"} withdrew it`;
    case "vault.access_granted":
      return `granted ${str("email") ?? "someone"} access ${grantDuration(str("expiresAt"))}`;
    case "vault.access_changed":
      return `${str("email") ?? "someone"} can now open it ${grantDuration(str("expiresAt"))}`;
    case "vault.access_expired": {
      const revoked = num("revokedShareLinks") ?? 0;
      return `${str("email") ?? "someone"}: access ended (expired)${
        revoked ? ` · ${revoked} share link${revoked === 1 ? "" : "s"} revoked` : ""
      }`;
    }
    case "vault.access_exported":
      return `${num("rows") ?? 0} grant${num("rows") === 1 ? "" : "s"} exported as CSV`;
    case "vault.access_revoked": {
      const revoked = num("revokedShareLinks") ?? 0;
      return `revoked ${str("email") ?? "someone"}'s access${
        revoked ? ` · ${revoked} share link${revoked === 1 ? "" : "s"} revoked` : ""
      }`;
    }
    // Account changes (Slice 7.2), recorded in each of the person's
    // workspaces.
    case "user.name_changed":
      return `name: ${str("from") || "none"} → ${str("to") ?? ""}`;
    case "user.email_changed":
      return `email: ${str("from") ?? ""} → ${str("to") ?? ""}`;
    case "user.password_changed":
      return "changed their password · other devices signed out";
    case "user.two_factor_reset": {
      // The operator's command (Slice 7.4) or an instance admin (9.3).
      const who = str("by") === "instance admin" ? "an instance admin" : "the operator";
      return str("email")
        ? `${who} reset ${str("email")}'s two-factor`
        : `${who} reset their two-factor`;
    }
    case "member.removed":
    case "member.left":
    case "user.deleted": {
      const revoked = num("revokedShareLinks") ?? 0;
      return `was ${str("role") ?? "member"}${
        revoked ? ` · ${revoked} share link${revoked === 1 ? "" : "s"} revoked` : ""
      }`;
    }
    // Groups (ADR-090).
    case "group.renamed":
      return `“${str("from")}” → “${str("to")}”`;
    case "group.member_added":
      return `added ${str("email") ?? "someone"}`;
    case "group.vault_added":
      return `opened the vault “${str("vaultName") ?? ""}” to it`;
    case "group.member_removed":
      return `removed ${str("email") ?? "someone"}${linksEnded(num("revokedShareLinks"))}`;
    case "group.vault_removed":
      return `closed the vault “${str("vaultName") ?? ""}” to it${linksEnded(num("revokedShareLinks"))}`;
    case "group.deleted": {
      const people = num("members") ?? 0;
      return `${people} ${people === 1 ? "person was" : "people were"} in it${linksEnded(num("revokedShareLinks"))}`;
    }
    // Service accounts (Slice 8.1).
    case "service_account.created":
      return `as ${str("role") ?? "reader"}`;
    case "service_account.renamed":
      return `“${str("from")}” → “${str("to")}”`;
    case "service_account.role_changed":
      return `${str("from")} → ${str("to")}`;
    case "service_account.deleted": {
      const tokens = num("revokedTokens") ?? 0;
      const grants = num("revokedVaultGrants") ?? 0;
      return `${tokens} token${tokens === 1 ? "" : "s"} and ${grants} vault grant${grants === 1 ? "" : "s"} ended`;
    }
    case "service_account.token_created": {
      const expires = str("expiresAt");
      return `token “${str("tokenName") ?? ""}” · ${expires ? `expires ${formatDateTime(expires)}` : "no expiry"}`;
    }
    case "service_account.token_revoked":
      return `token “${str("tokenName") ?? ""}”`;
    // Webhooks (Slice 10.2).
    case "webhook.created":
    case "webhook.deleted":
      return str("host") ?? "";
    case "webhook.disabled":
      return str("reason") === "gone" ? "the receiver is gone" : "it kept failing";
    case "webhook.updated":
      return [
        str("previousName") && `was “${str("previousName")}”`,
        str("host") && `${str("previousHost")} → ${str("host")}`,
        Array.isArray(e.metadata["events"]) && "events changed",
        e.metadata["enabled"] === true && "turned on",
        e.metadata["enabled"] === false && "turned off",
      ]
        .filter(Boolean)
        .join(" · ");
    default:
      return "";
  }
}

const linksEnded = (n = 0) => (n ? ` · ${n} share link${n === 1 ? "" : "s"} revoked` : "");

/**
 * Tone per action, as quiet color. Openings are the log's heartbeat
 * (sage, the record color); revocations and deletions are the irreversible
 * facts (error); creations are new things (lavender); edits stay neutral.
 * Never a dot — the color rides on words (DESIGN.md).
 */
export function actionTone(action: string): "error" | "sage" | "lav" | "neutral" {
  if (
    action.endsWith(".revoked") ||
    action.endsWith(".deleted") ||
    action.endsWith(".purged") ||
    action.endsWith(".unlock_failed")
  ) {
    return "error";
  }
  if (action.endsWith(".viewed")) return "sage";
  if (action.endsWith(".created") || action.endsWith("restored")) return "lav";
  return "neutral";
}

/** Where the entry's resource lives in the app, if it still can be opened. */
export function resourceHref(e: AuditEntry): string | null {
  if (!e.resourceId) return null;
  if (e.resourceType === "vault" && !["vault.deleted", "vault.purged"].includes(e.action))
    return `/vaults/${e.resourceId}`;
  if (e.resourceType === "access_request") return "/access-requests";
  if (e.resourceType === "group" && e.action !== "group.deleted") {
    return `/settings/groups/${e.resourceId}`;
  }
  if (e.resourceType === "service_account" && e.action !== "service_account.deleted") {
    return `/settings/service-accounts/${e.resourceId}`;
  }
  if (e.resourceType === "webhook" && e.action !== "webhook.deleted") {
    return `/settings/webhooks/${e.resourceId}`;
  }
  if (e.resourceType === "secret" && typeof e.metadata["vaultId"] === "string") {
    return `/vaults/${e.metadata["vaultId"]}/secrets/${e.resourceId}`;
  }
  if (e.resourceType === "secret_request" && typeof e.metadata["vaultId"] === "string") {
    return `/vaults/${e.metadata["vaultId"]}`;
  }
  if (
    e.resourceType === "share_link" &&
    typeof e.metadata["vaultId"] === "string" &&
    typeof e.metadata["secretId"] === "string"
  ) {
    return `/vaults/${e.metadata["vaultId"]}/secrets/${e.metadata["secretId"]}`;
  }
  return null;
}
