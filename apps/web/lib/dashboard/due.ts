import { relativeDays } from "@/lib/format";
import type { DueSecret } from "@/types";

/** Why a secret needs doing something about, and how to say it. */
export interface DueState {
  reason: "expired" | "expiring" | "overdue";
  text: string;
}

/** An expiry comes before a reminder: past it, whatever uses the secret stops. */
export function dueState(secret: Pick<DueSecret, "expiresAt" | "rotationDueAt">): DueState {
  const now = Date.now();
  const expires = secret.expiresAt ? new Date(secret.expiresAt).getTime() : Infinity;
  const change = secret.rotationDueAt ? new Date(secret.rotationDueAt).getTime() : Infinity;
  if (secret.expiresAt && expires <= now) {
    return { reason: "expired", text: `expired ${relativeDays(secret.expiresAt)}` };
  }
  // Overdue, with an expiry that is still far off.
  if (change <= now && expires > now + 7 * 86_400_000) {
    const days = Math.round((now - change) / 86_400_000);
    return {
      reason: "overdue",
      text: days === 0 ? "due today" : `${days} ${days === 1 ? "day" : "days"} overdue`,
    };
  }
  return { reason: "expiring", text: `expires ${relativeDays(secret.expiresAt ?? "")}` };
}

/** "Lena", "Lena and Ravi", "Lena, Ravi and 3 others". */
export function nameSome(names: string[]): string {
  if (names.length <= 2) return names.join(" and ");
  const others = names.length - 2;
  return `${names[0]}, ${names[1]} and ${others} ${others === 1 ? "other" : "others"}`;
}
