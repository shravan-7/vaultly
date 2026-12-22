import { formatDateTime } from "@/lib/format";
import type { Webhook, WebhookDelivery } from "@/services/webhooks";

/** Whether a webhook works, in a word or two, and how it looks. */
export function webhookState(
  w: Pick<Webhook, "enabled" | "disabledReason" | "failingSince" | "lastStatus">,
): { label: string; tone: "ok" | "bad" | "quiet" } {
  if (!w.enabled) {
    return w.disabledReason
      ? { label: "Turned off: failing", tone: "bad" }
      : { label: "Off", tone: "quiet" };
  }
  if (w.failingSince) return { label: "Failing", tone: "bad" };
  if (!w.lastStatus) return { label: "Nothing sent yet", tone: "quiet" };
  return { label: "Working", tone: "ok" };
}

/** What came of a delivery so far. */
export function deliveryOutcome(d: WebhookDelivery): string {
  const answer = d.responseStatus !== null ? `HTTP ${d.responseStatus}` : d.error;
  const tries = `${d.attempts} ${d.attempts === 1 ? "attempt" : "attempts"}`;
  switch (d.status) {
    case "delivered":
      return `${answer} · ${d.durationMs ?? 0} ms`;
    case "failed":
      return [answer, d.attempts > 0 && tries].filter(Boolean).join(" · ");
    default:
      if (d.attempts === 0 || !answer) return "On its way";
      return `${answer} · ${tries}${d.nextAttemptAt ? `, next ${formatDateTime(d.nextAttemptAt)}` : ""}`;
  }
}
