import { describe, expect, it } from "vitest";
import type { WebhookDelivery } from "@/services/webhooks";
import { deliveryOutcome, webhookState } from "./describe";

const on = { enabled: true, disabledReason: null, failingSince: null, lastStatus: null } as const;

describe("webhookState", () => {
  it("tells working, failing, off and turned off apart", () => {
    expect(webhookState(on).label).toBe("Nothing sent yet");
    expect(webhookState({ ...on, lastStatus: "delivered" })).toEqual({
      label: "Working",
      tone: "ok",
    });
    expect(webhookState({ ...on, failingSince: "2026-12-22T10:00:00Z" }).label).toBe("Failing");
    expect(webhookState({ ...on, enabled: false }).label).toBe("Off");
    expect(webhookState({ ...on, enabled: false, disabledReason: "gone" }).tone).toBe("bad");
  });
});

describe("deliveryOutcome", () => {
  const d: WebhookDelivery = {
    id: "d1",
    event: "vault.created",
    status: "pending",
    attempts: 0,
    nextAttemptAt: "2026-12-22T10:00:00Z",
    lastAttemptAt: null,
    responseStatus: null,
    responseBody: "",
    error: "",
    durationMs: null,
    createdAt: "2026-12-22T10:00:00Z",
  };
  it("says where it is", () => {
    expect(deliveryOutcome(d)).toBe("On its way");
    expect(deliveryOutcome({ ...d, attempts: 1 })).toBe("On its way");
    expect(deliveryOutcome({ ...d, attempts: 1, error: "Timed out" })).toMatch(
      /^Timed out · 1 attempt, next /,
    );
    expect(
      deliveryOutcome({
        ...d,
        status: "delivered",
        attempts: 2,
        responseStatus: 204,
        durationMs: 41,
      }),
    ).toBe("HTTP 204 · 41 ms");
    expect(deliveryOutcome({ ...d, status: "failed", attempts: 8, responseStatus: 500 })).toBe(
      "HTTP 500 · 8 attempts",
    );
    expect(deliveryOutcome({ ...d, status: "failed", error: "Not sent" })).toBe("Not sent");
  });
});
