import { act, render } from "@testing-library/react";
import { AxiosError } from "axios";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type * as Refresh from "@/lib/auth/refresh";

const refresh = vi.hoisted(() => vi.fn<() => Promise<string>>());
vi.mock("@/lib/auth/refresh", async (importOriginal) => ({
  isSessionOver: (await importOriginal<typeof Refresh>()).isSessionOver,
  refreshAccessToken: refresh,
}));
vi.mock("@/services/api-client", () => ({
  API_BASE_URL: "",
  apiClient: { get: () => Promise.resolve({ data: { data: { id: "u1" } } }) },
}));

import { authStore } from "@/lib/auth/store";
import { SessionBootstrap } from "./session-bootstrap";

const failure = (status?: number) =>
  new AxiosError("no", undefined, undefined, null, status ? ({ status } as never) : undefined);

beforeEach(() => {
  vi.useFakeTimers();
  authStore.getState().clearSession();
  refresh.mockReset();
});
afterEach(() => {
  vi.useRealTimers();
});

it("asks again until the API can be reached", async () => {
  refresh.mockRejectedValueOnce(failure()).mockRejectedValueOnce(failure(502));
  refresh.mockResolvedValue("token");
  render(<SessionBootstrap />);
  await act(() => vi.advanceTimersByTimeAsync(1_999));
  expect(refresh).toHaveBeenCalledTimes(1);
  await act(() => vi.advanceTimersByTimeAsync(1));
  expect(refresh).toHaveBeenCalledTimes(2);
  await act(() => vi.advanceTimersByTimeAsync(4_000));
  expect(refresh).toHaveBeenCalledTimes(3);
  expect(authStore.getState().isAuthenticated).toBe(true);
  await act(() => vi.advanceTimersByTimeAsync(60_000));
  expect(refresh).toHaveBeenCalledTimes(3);
});

it("asks once when the session is over, and no more once the page is left", async () => {
  refresh.mockRejectedValue(failure(401));
  const page = render(<SessionBootstrap />);
  await act(() => vi.advanceTimersByTimeAsync(60_000));
  expect(refresh).toHaveBeenCalledTimes(1);
  page.unmount();

  refresh.mockReset().mockRejectedValue(failure());
  const next = render(<SessionBootstrap />);
  await act(() => vi.advanceTimersByTimeAsync(0));
  next.unmount();
  await act(() => vi.advanceTimersByTimeAsync(60_000));
  expect(refresh).toHaveBeenCalledTimes(1);
});
