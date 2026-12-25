import { describe, expect, it } from "vitest";
import { greeting } from "./greeting";

const at = (hour: number) => new Date(2026, 11, 25, hour);

describe("greeting", () => {
  it("goes by the hour", () => {
    expect([4, 5, 11, 12, 17, 18, 23].map((h) => greeting(at(h)))).toEqual([
      "Good evening",
      "Good morning",
      "Good morning",
      "Good afternoon",
      "Good afternoon",
      "Good evening",
      "Good evening",
    ]);
  });

  it("uses the first name, if there is one", () => {
    expect(greeting(at(9), " Mira  Holt ")).toBe("Good morning, Mira");
    expect(greeting(at(9), "  ")).toBe("Good morning");
  });
});
