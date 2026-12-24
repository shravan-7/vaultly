import type { ShareState } from "@/types";

/** How a link stands, in a word and its color. */
export const SHARE_STATE: Record<ShareState, { label: string; tone: "sage" | "quiet" | "error" }> =
  {
    active: { label: "Active", tone: "sage" },
    expired: { label: "Expired", tone: "quiet" },
    exhausted: { label: "Used up", tone: "quiet" },
    revoked: { label: "Revoked", tone: "error" },
    locked: { label: "Locked", tone: "error" },
  };
