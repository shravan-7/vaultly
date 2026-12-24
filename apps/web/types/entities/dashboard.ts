import type { SecretType } from "./secret";

/**
 * The dashboard's counts (Slice 7.5): each is the number the page it links
 * to shows the caller.
 */
export interface DashboardSummary {
  vaults: number;
  secrets: number;
  expiringSoon: number;
  pendingRequests: number;
  /** `queue`: everyone's, waiting on the caller. `mine`: their own. */
  requestsScope: "queue" | "mine";
  /** Null for a role that can't share. */
  activeShareLinks: number | null;
}

/** A secret that expires within 7 days, has expired, or is overdue to change. */
export interface DueSecret {
  id: string;
  vaultId: string;
  vaultName: string;
  type: SecretType;
  label: string;
  expiresAt: string | null;
  /** When its values should change; null without an interval. */
  rotationDueAt: string | null;
  /** The caller made it. */
  mine: boolean;
}

/** What needs doing, and how the secrets are kept (ADR-093). */
export interface DashboardAttention {
  /** The first few; `dueTotal` says how many there are. */
  due: DueSecret[];
  dueTotal: number;
  /** Who left while values they had are in use; null without the audit log. */
  departures:
    { userId: string; email: string; fullName: string; leftAt: string; toChange: number }[] | null;
  upkeep: {
    /** Secrets with an interval to change in, and those past it. */
    reminded: number;
    overdue: number;
    /** Secrets that aren't notes, and those with an interval or an expiry. */
    credentials: number;
    planned: number;
  };
  /** When the caller last had values checked. */
  healthCheckedAt: string | null;
}

export interface ActivityCount {
  opened: number;
  changed: number;
  shared: number;
}

/** How much was done with secrets lately, by day (ADR-094). */
export interface DashboardActivity {
  /** Oldest first, ending with today; `date` is 2026-12-24. */
  days: (ActivityCount & { date: string })[];
  /** The total for as many days before them. */
  previous: ActivityCount;
}

export interface UpcomingEvent {
  kind: "expires" | "change" | "access_ends";
  at: string;
  vaultId: string;
  vaultName: string;
  /** The secret, or whose access ends; so is `label`. */
  subjectId: string;
  label: string;
}

/** What the next 30 days bring (ADR-094): the first few of each kind. */
export interface DashboardUpcoming {
  events: UpcomingEvent[];
  totals: { expires: number; change: number; accessEnds: number };
}

/** A secret, and where it is. */
interface SecretPlace {
  id: string;
  vaultId: string;
  vaultName: string;
  label: string;
}

/** What stands out in the audit log, and who can open what (ADR-095). */
export interface DashboardInsights {
  /** Someone opened far more secrets than they do; `usual` is 0 if they rarely open any. */
  busyDays: { actorId: string; name: string; date: string; opened: number; usual: number }[];
  exports: {
    vaultId: string;
    vaultName: string;
    actorId: string | null;
    name: string;
    at: string;
    /** There was no other in the 90 days before. */
    first: boolean;
  }[];
  /** Service accounts that opened secrets they never had before; `label` is the latest's. */
  firstOpens: { actorId: string; name: string; opened: number; label: string; at: string }[];
  /** Not opened or changed in 90 days: the oldest of `unusedTotal`. */
  unused: (SecretPlace & { createdAt: string })[];
  unusedTotal: number;
  /** In the last 30 days. */
  mostOpened: (SecretPlace & { opened: number })[];
  /** Those the most can open, of `vaultsTotal`. */
  vaults: { id: string; name: string; people: number; services: number; secrets: number }[];
  vaultsTotal: number;
}
