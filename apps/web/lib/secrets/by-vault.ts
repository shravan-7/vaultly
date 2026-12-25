import { SECRET_BULK_MAX } from "@/types";

/** A change across vaults that stopped partway: what was done, and why it stopped. */
export class PartlyDone extends Error {
  constructor(
    readonly done: string[],
    override readonly cause: unknown,
  ) {
    super("Some of the secrets weren't changed");
  }
}

export interface Placed {
  id: string;
  vaultId: string;
}

/** Secrets as requests to change several take them: one vault's, and not too many, in each. */
export function byVault(secrets: Placed[]): [vaultId: string, secretIds: string[]][] {
  const vaults = new Map<string, string[]>();
  for (const s of secrets) vaults.set(s.vaultId, [...(vaults.get(s.vaultId) ?? []), s.id]);
  return [...vaults].flatMap(([vaultId, ids]) =>
    Array.from({ length: Math.ceil(ids.length / SECRET_BULK_MAX) }, (_, i): [string, string[]] => [
      vaultId,
      ids.slice(i * SECRET_BULK_MAX, (i + 1) * SECRET_BULK_MAX),
    ]),
  );
}
