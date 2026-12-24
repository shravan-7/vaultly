import type { VaultGrant } from "@/types";

/**
 * Someone can hold several grants for one vault (ADR-090): their own, and one
 * through each group they are in. They can open it while any of them lasts.
 */

type VaultOfGrant = VaultGrant & { vaultId: string; vaultName: string };

export interface OpenVault {
  vaultId: string;
  vaultName: string;
  /** When the last of the grants ends; null if one doesn't. */
  expiresAt: string | null;
  groups: string[];
}

/** One entry per vault, in the order given. */
export function openVaults(grants: readonly VaultOfGrant[]): OpenVault[] {
  const byVault = new Map<string, OpenVault>();
  for (const g of grants) {
    const seen = byVault.get(g.vaultId);
    if (!seen) {
      byVault.set(g.vaultId, {
        vaultId: g.vaultId,
        vaultName: g.vaultName,
        expiresAt: g.expiresAt,
        groups: g.group ? [g.group.name] : [],
      });
      continue;
    }
    if (g.group) seen.groups.push(g.group.name);
    if (seen.expiresAt && (!g.expiresAt || g.expiresAt > seen.expiresAt)) {
      seen.expiresAt = g.expiresAt;
    }
  }
  return [...byVault.values()];
}

/** What revoking a person's own grant did, given the groups that still open the vault. */
export function revokedText(name: string, vault: string, groups: readonly string[]): string {
  return groups.length > 0
    ? `${name} can still open ${vault} through ${groups.join(", ")}.`
    : `${name} can no longer open ${vault}. Their share links into it were revoked.`;
}

/** How long a grant lasts. Each preset counts from when it's granted. */
export const GRANT_DURATIONS = [
  { value: "1h", label: "1 hour", ms: 60 * 60 * 1000 },
  { value: "1d", label: "1 day", ms: 24 * 60 * 60 * 1000 },
  { value: "7d", label: "7 days", ms: 7 * 24 * 60 * 60 * 1000 },
  { value: "30d", label: "30 days", ms: 30 * 24 * 60 * 60 * 1000 },
  { value: "permanent", label: "Permanent", ms: null },
] as const;

export type Duration = (typeof GRANT_DURATIONS)[number]["value"];

/** The grant's end for a preset, from now; null for permanent. */
export function grantExpiry(duration: Duration, now = Date.now()): string | null {
  const ms = GRANT_DURATIONS.find((d) => d.value === duration)?.ms ?? null;
  return ms === null ? null : new Date(now + ms).toISOString();
}
