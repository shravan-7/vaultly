import { describe, expect, it } from "vitest";
import { initialsFor } from "./initials";

describe("initialsFor", () => {
  it.each([
    ["Mira Holt", "m@example.com", "MH"],
    ["Ana María de la Cruz", "a@example.com", "AM"],
    ["cher", "c@example.com", "C"],
    ["  ", "someone@example.com", "S"],
    ["🦊 Fox", "f@example.com", "🦊F"],
    ["", "", "·"],
  ])("%s, %s: %s", (name, email, initials) => {
    expect(initialsFor(name, email)).toBe(initials);
  });
});
