import { describe, expect, it } from "vitest";
import { formatDate, timeAgo } from "./format";

describe("timeAgo", () => {
  const now = new Date(2026, 11, 25, 15, 0).getTime();
  const at = (...parts: [number, number, number, number, number]) =>
    new Date(...parts).toISOString();
  it.each([
    [at(2026, 11, 25, 15, 1), "just now"], // a clock a little ahead
    [at(2026, 11, 25, 15, 0), "just now"],
    [at(2026, 11, 25, 14, 59), "1 min ago"],
    [at(2026, 11, 25, 14, 0), "1 hour ago"],
    [at(2026, 11, 25, 0, 5), "14 hours ago"],
    [at(2026, 11, 24, 23, 55), "yesterday"],
    [at(2026, 11, 24, 0, 5), "yesterday"],
    [at(2026, 11, 19, 12, 0), "6 days ago"],
  ])("%s is %s", (iso, said) => expect(timeAgo(iso, now)).toBe(said));

  it("still counts minutes across midnight", () => {
    const early = new Date(2026, 11, 25, 0, 10).getTime();
    expect(timeAgo(at(2026, 11, 24, 23, 50), early)).toBe("20 min ago");
  });

  it("gives the date after a week", () => {
    const old = at(2026, 11, 18, 12, 0);
    expect(timeAgo(old, now)).toBe(formatDate(old));
  });
});
