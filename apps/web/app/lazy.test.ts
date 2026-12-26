import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { unlessLeaving } from "./lazy";

const gone = new TypeError("error loading dynamically imported module: /assets/vault.js");

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

it("says at once that a file is gone", async () => {
  await expect(unlessLeaving(() => Promise.reject(gone))).rejects.toBe(gone);
});

it("says nothing while the page is being left, and tries again if it wasn't", async () => {
  const load = vi.fn<() => Promise<string>>().mockRejectedValueOnce(gone).mockResolvedValue("page");
  const settled = vi.fn();
  window.dispatchEvent(new Event("beforeunload"));
  const loading = unlessLeaving(load);
  loading.then(settled, settled);
  await vi.advanceTimersByTimeAsync(9_000);
  expect(settled).not.toHaveBeenCalled();
  await vi.advanceTimersByTimeAsync(1_000);
  await expect(loading).resolves.toBe("page");
});
