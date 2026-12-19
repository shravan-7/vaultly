import { describe, expect, it } from "vitest";
import {
  CHARACTER_SETS,
  CHARSET,
  DEFAULT_CHARACTERS,
  DEFAULT_PASSPHRASE,
  GENERATED_VALUE_LENGTH,
  MAX_LENGTH,
  MAX_WORDS,
  entropyBits,
  generateCharacters,
  generatePassphrase,
  generateSecretValue,
  loadWordlist,
  randomIndex,
} from "./generate";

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

describe("generateCharacters", () => {
  it("draws only from the chosen sets, with one of each", () => {
    for (let i = 0; i < 50; i++) {
      const value = generateCharacters({ length: 12, sets: ["digits", "symbols"] });
      expect(value).toHaveLength(12);
      for (const c of value) expect(CHARACTER_SETS.digits + CHARACTER_SETS.symbols).toContain(c);
      expect([...value].some((c) => CHARACTER_SETS.digits.includes(c))).toBe(true);
      expect([...value].some((c) => CHARACTER_SETS.symbols.includes(c))).toBe(true);
    }
  });

  it("keeps the length in bounds and refuses no sets", () => {
    expect(generateCharacters({ length: 9999, sets: ["lowercase"] })).toHaveLength(MAX_LENGTH);
    expect(generateCharacters({ length: 1, sets: ["lowercase", "digits"] })).toHaveLength(2);
    expect(() => generateCharacters({ length: 12, sets: [] })).toThrow(RangeError);
  });
});

describe("generatePassphrase", () => {
  it("joins the asked-for number of list words", async () => {
    const list = await loadWordlist();
    expect(list).toHaveLength(7776);
    expect(new Set(list).size).toBe(7776);
    const value = generatePassphrase({ words: 5, separator: ".", capitalize: false }, list);
    const words = value.split(".");
    expect(words).toHaveLength(5);
    for (const w of words) expect(list).toContain(w);
  });

  it("capitalizes and clamps", () => {
    const list = ["alpha", "bravo"];
    const value = generatePassphrase({ words: 99, separator: " ", capitalize: true }, list);
    const words = value.split(" ");
    expect(words).toHaveLength(MAX_WORDS);
    for (const w of words) expect(["Alpha", "Bravo"]).toContain(w);
  });
});

describe("randomIndex", () => {
  it("covers the range evenly enough", () => {
    const counts = new Map<number, number>();
    for (let i = 0; i < 3000; i++) {
      const n = randomIndex(3);
      counts.set(n, (counts.get(n) ?? 0) + 1);
    }
    expect([...counts.keys()].sort()).toEqual([0, 1, 2]);
    for (const c of counts.values()) expect(c).toBeGreaterThan(800);
  });
});

describe("entropyBits", () => {
  it("counts the choices, not the value", () => {
    expect(entropyBits(DEFAULT_CHARACTERS)).toBe(Math.floor(24 * Math.log2(CHARSET.length)));
    expect(entropyBits({ ...DEFAULT_PASSPHRASE, words: 6 })).toBe(77);
    expect(entropyBits({ ...DEFAULT_CHARACTERS, sets: [] })).toBe(0);
  });
});
