import { describe, expect, it } from "vitest";
import { axisTop, changeSince } from "./activity";

describe("axisTop", () => {
  it("is round, even, and never below the highest bar", () => {
    expect([0, 1, 3, 9, 10, 11, 47, 61, 101, 950].map(axisTop)).toEqual([
      2, 2, 4, 10, 10, 20, 60, 80, 200, 1000,
    ]);
    for (let most = 0; most < 2000; most++) {
      expect(axisTop(most)).toBeGreaterThanOrEqual(most);
      expect(axisTop(most) % 2).toBe(0);
    }
  });
});

describe("changeSince", () => {
  it("compares with the period before", () => {
    expect(changeSince(110, 100)).toBe("up 10%");
    expect(changeSince(50, 100)).toBe("down 50%");
    expect(changeSince(7, 7)).toBe("no change");
    expect(changeSince(1001, 1000)).toBe("about the same");
  });
  it("gives no percentage of a handful", () => {
    expect(changeSince(5, 0)).toBe("up from 0");
    expect(changeSince(1, 4)).toBe("down from 4");
  });
});
