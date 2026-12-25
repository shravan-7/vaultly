import { describe, expect, it } from "vitest";
import { isUnmistakable } from "./hooks";

describe("isUnmistakable", () => {
  const with_ = (name: string) =>
    isUnmistakable("x", [
      ["x", name],
      ["m", "Mira Holt"],
    ]);
  it("trusts a name nobody else has", () => {
    expect(with_("Jonas Weber")).toBe(true);
    expect(with_("Мирослава Иванова")).toBe(true);
  });
  it("doesn't trust one that reads like another's, or like Vaultly's", () => {
    expect(with_("mira  holt")).toBe(false);
    expect(with_("Mira Holt.")).toBe(false);
    expect(with_("Mirа Holt")).toBe(false); // a Cyrillic а
    expect(with_("Vaultly")).toBe(false);
    expect(with_("···")).toBe(false);
  });
  it("leaves someone who left to their address", () => {
    expect(isUnmistakable("gone", [["m", "Mira Holt"]])).toBe(true);
  });
});
