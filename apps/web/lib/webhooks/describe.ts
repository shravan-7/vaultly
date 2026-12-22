import { formatDateTime } from "@/lib/format";
import type { Webhook, WebhookDelivery, WebhookFormat } from "@/services/webhooks";

/** The formats, and where each service hands out the URL. */
export const WEBHOOK_FORMATS: Record<
  WebhookFormat,
  { label: string; hint: string; placeholder: string }
> = {
  json: {
    label: "Signed JSON",
    hint: "For your own systems: the whole event, signed.",
    placeholder: "https://example.com/hooks/vaultly",
  },
  slack: {
    label: "Slack",
    hint: "In Slack, add an app with Incoming Webhooks and copy its URL. Mattermost and Rocket.Chat take this format too.",
    placeholder: "https://hooks.slack.com/services/…",
  },
  discord: {
    label: "Discord",
    hint: "In the channel's settings, open Integrations, then Webhooks, and copy the URL.",
    placeholder: "https://discord.com/api/webhooks/…",
  },
  teams: {
    label: "Microsoft Teams",
    hint: "In the channel, open Workflows, pick the one that posts when a webhook request is received, and copy its URL.",
    placeholder: "https://….api.powerplatform.com/powerautomate/automations/…",
  },
};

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
