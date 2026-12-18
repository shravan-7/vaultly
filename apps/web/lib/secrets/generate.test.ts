import { describe, expect, it } from "vitest";
import { CHARSET, GENERATED_VALUE_LENGTH, generateSecretValue } from "./generate";

const AMBIGUOUS = new Set(["0", "O", "1", "l", "I"]);

describe("generateSecretValue", () => {
  it("returns the requested length of charset members", () => {
    for (let i = 0; i < 50; i++) {
      const value = generateSecretValue();
      expect(value).toHaveLength(GENERATED_VALUE_LENGTH);
      for (const c of value) expect(CHARSET).toContain(c);
    }
    expect(generateSecretValue(8)).toHaveLength(8);
    expect(generateSecretValue(0)).toBe("");
  });

  it("never emits the ambiguous characters people mistype", () => {
    for (let i = 0; i < 50; i++) {
      for (const c of generateSecretValue()) {
        expect(AMBIGUOUS.has(c)).toBe(false);
      }
    }
  });

  it("does not repeat itself (it is actually random)", () => {
    const values = new Set(Array.from({ length: 20 }, () => generateSecretValue()));
    expect(values.size).toBe(20);
  });
});
