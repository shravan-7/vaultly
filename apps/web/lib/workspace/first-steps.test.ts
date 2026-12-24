import { describe, expect, it } from "vitest";
import { firstSteps } from "./first-steps";

const done = (vaults: number, secrets: number, people: number) =>
  firstSteps({ vaults, secrets }, people)?.map((s) => s.done) ?? null;

describe("firstSteps", () => {
  it("ticks each once it's there, and ends with the last", () => {
    expect(done(0, 0, 1)).toEqual([false, false, false]);
    expect(done(1, 0, 1)).toEqual([true, false, false]);
    expect(done(1, 3, 1)).toEqual([true, true, false]);
    expect(done(0, 0, 2)).toEqual([false, false, true]);
    expect(done(1, 1, 2)).toBeNull();
  });
});
