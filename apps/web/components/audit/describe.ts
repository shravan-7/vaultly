import type { AuditEntry } from "@/types";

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
    case "secret.version_viewed":
      return `opened v${num("version")}`;
    case "secret.version_restored":
      return `v${num("restoredVersion")} restored as v${num("version")}`;
    case "secret.version_labeled":
      return str("versionLabel")
        ? `v${num("version")} labeled “${str("versionLabel")}”`
        : `v${num("version")} label cleared`;
    case "secret.restored":
      return `out of the trash (${str("status") ?? "active"})`;
    case "vault.updated": {
      const changed = list("changed");
      return str("from") ? `renamed from “${str("from")}”` : changed.join(", ");
    }
    case "vault.deleted":
      return `with ${num("secretCount") ?? 0} secrets`;
    case "workspace.renamed":
      return `“${str("from")}” → “${str("to")}”`;
    default:
      return "";
  }
}

/**
 * Badge ink per action. Openings and deletions are the irreversible facts the
 * design reserves red for (DESIGN.md: "logged openings", revocations); new
 * things are indigo; edits stay neutral.
 */
export function actionTone(action: string): "red" | "indigo" | "neutral" {
  if (
    action.endsWith(".viewed") ||
    action.endsWith(".version_viewed") ||
    action.endsWith(".deleted")
  ) {
    return "red";
  }
  if (action.endsWith(".created") || action.endsWith("restored")) return "indigo";
  return "neutral";
}

/** Where the entry's resource lives in the app, if it still can be opened. */
export function resourceHref(e: AuditEntry): string | null {
  if (!e.resourceId) return null;
  if (e.resourceType === "vault" && e.action !== "vault.deleted") return `/vaults/${e.resourceId}`;
  if (e.resourceType === "secret" && typeof e.metadata["vaultId"] === "string") {
    return `/vaults/${e.metadata["vaultId"]}/secrets/${e.resourceId}`;
  }
  return null;
}
