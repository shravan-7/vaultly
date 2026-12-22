import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { gatherTopics } from "./gather";

const load = vi.fn<(topics: string[]) => void>();

beforeEach(() => {
  vi.useFakeTimers();
  load.mockReset();
});
afterEach(() => vi.useRealTimers());

test("the first change is loaded at once, a burst as one", () => {
  const changes = gatherTopics(load);
  changes.add(["vaults"]);
  changes.add(["vaults", "audit"]);
  vi.advanceTimersByTime(300);
  expect(load.mock.calls).toEqual([[["vaults", "audit"]]]);
});

test("changes that keep coming are loaded less and less often, then at once again", () => {
  const changes = gatherTopics(load);
  for (let s = 0; s < 120; s += 1) {
    changes.add(["secrets"]);
    vi.advanceTimersByTime(1_000);
  }
  // At about 0, 3, 9, 21, 45, 75 and 105 seconds, not 40 times.
  expect(load.mock.calls.length).toBeLessThanOrEqual(7);
  expect(load.mock.calls.length).toBeGreaterThanOrEqual(6);

  vi.advanceTimersByTime(90_000);
  load.mockClear();
  changes.add(["secrets"]);
  vi.advanceTimersByTime(300);
  expect(load).toHaveBeenCalledTimes(1);
  changes.add(["secrets"]);
  vi.advanceTimersByTime(3_300);
  expect(load).toHaveBeenCalledTimes(2);
});

test("nothing is loaded after it's stopped", () => {
  const changes = gatherTopics(load);
  changes.add(["vaults"]);
  changes.stop();
  vi.advanceTimersByTime(60_000);
  expect(load).not.toHaveBeenCalled();
});
