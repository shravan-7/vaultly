import { describe, expect, it } from "vitest";
import { isUnmistakable } from "./hooks";

describe("isUnmistakable", () => {
  const named = (name: string) =>
    isUnmistakable("x", [
      ["x", name],
      ["m", "Mira Holt"],
      ["i", "Ilya Corn"],
    ]);

  it.each(["Jonas Weber", "Zoë D’Arcy-Núñez", "J. Weber"])("trusts %s", (name) =>
    expect(named(name)).toBe(true),
  );

  it.each([
    ["another's name", "mira  holt"],
    ["with an accent", "Míra Holt"],
    ["with a dot", "Mira Holt."],
    ["with lookalike letters", "Mlra HoIt"],
    ["rn for m, and back", "llya Com"],
    ["a Cyrillic letter", "Mir\u0430 Holt"],
    ["all Cyrillic", "\u0410\u0441\u0430"],
    ["a digit for a letter", "Mira H0lt"],
    ["an address", "mira@acme.example"],
    ["the app's own", "Vaultly"],
    ["the app's own, disguised", "VauItly"],
    ["what the app calls an account", "A service account"],
    ["what the app calls someone gone", "Deleted user"],
    ["a hidden character", "Mira\u200b Holt"],
    ["no letters", "···"],
  ])("doesn't trust %s", (_, name) => expect(named(name)).toBe(false));

  it("leaves someone who left to their address", () => {
    expect(isUnmistakable("gone", [["m", "Mira Holt"]])).toBe(true);
  });
});
