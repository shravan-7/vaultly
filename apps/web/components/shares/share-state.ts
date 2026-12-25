import type { ShareState } from "@/types";

/** How a link stands, in a word and its color. */
export const SHARE_STATE: Record<ShareState, { label: string; tone: "brand" | "quiet" | "error" }> =
  {
    active: { label: "Active", tone: "brand" },
    expired: { label: "Expired", tone: "quiet" },
    exhausted: { label: "Used up", tone: "quiet" },
    revoked: { label: "Revoked", tone: "error" },
    locked: { label: "Locked", tone: "error" },
  };
