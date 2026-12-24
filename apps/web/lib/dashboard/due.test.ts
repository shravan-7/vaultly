import { describe, expect, it } from "vitest";
import { dueState, nameSome } from "./due";

const inDays = (days: number) => new Date(Date.now() + days * 86_400_000).toISOString();

describe("dueState", () => {
  it("says when a secret expires, or did", () => {
    expect(dueState({ expiresAt: inDays(2), rotationDueAt: null })).toEqual({
      reason: "expiring",
      text: "expires in 2 days",
    });
    expect(dueState({ expiresAt: inDays(-3), rotationDueAt: null })).toEqual({
      reason: "expired",
      text: "expired 3 days ago",
    });
  });

  it("says how long a change is overdue", () => {
    expect(dueState({ expiresAt: null, rotationDueAt: inDays(-12) }).text).toBe("12 days overdue");
    expect(dueState({ expiresAt: inDays(90), rotationDueAt: inDays(-1) }).text).toBe(
      "1 day overdue",
    );
    expect(dueState({ expiresAt: null, rotationDueAt: inDays(0) }).text).toBe("due today");
  });

  it("puts an expiry before a reminder", () => {
    expect(dueState({ expiresAt: inDays(1), rotationDueAt: inDays(-40) }).reason).toBe("expiring");
  });
});

describe("nameSome", () => {
  it("names two, and counts the rest", () => {
    expect(nameSome(["Lena"])).toBe("Lena");
    expect(nameSome(["Lena", "Ravi"])).toBe("Lena and Ravi");
    expect(nameSome(["Lena", "Ravi", "Mira"])).toBe("Lena, Ravi and 1 other");
    expect(nameSome(["Lena", "Ravi", "Mira", "Ana"])).toBe("Lena, Ravi and 2 others");
  });
});
