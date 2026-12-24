import { describe, expect, it } from "vitest";
import type { UpcomingEvent } from "@/types";
import { placeOnLines } from "./timeline";

const NOW = Date.UTC(2026, 11, 24);
const event = (days: number, label = "Stripe live key"): UpcomingEvent => ({
  kind: "expires",
  at: new Date(NOW + days * 86_400_000).toISOString(),
  vaultId: "v",
  vaultName: "Payments",
  subjectId: `${label}${days}`,
  label,
});
const place = (events: UpcomingEvent[]) => placeOnLines(events, (e) => e.label, NOW);

describe("placeOnLines", () => {
  it("keeps events with room between them on one line", () => {
    const { placed, lines, left } = place([event(0), event(15), event(29)]);
    expect(placed.map((p) => p.at)).toEqual([0, 50, (29 / 30) * 100]);
    expect([lines, left]).toEqual([1, 0]);
    expect(placed.map((p) => p.before)).toEqual([false, false, true]);
  });

  it("moves a label that would cover another to the next line", () => {
    const { placed, lines } = place([event(3), event(4), event(20)]);
    expect(placed.map((p) => p.line)).toEqual([0, 1, 0]);
    expect(lines).toBe(2);
  });

  it("counts what has no room", () => {
    const { placed, lines, left } = place([event(1), event(1), event(1), event(1), event(1)]);
    expect([placed.length, lines, left]).toEqual([3, 3, 2]);
  });

  it("has a line when nothing is coming", () => {
    expect(place([])).toEqual({ placed: [], lines: 1, left: 0 });
  });
});
