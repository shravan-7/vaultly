import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";

const signOutIdle = vi.fn(async () => {});
vi.mock("@/lib/auth/session", () => ({ signOutIdle: () => signOutIdle() }));
vi.mock("@/lib/navigation", () => ({ usePathname: () => "/vaults" }));
let minutes = 10;
vi.mock("@/lib/instance", () => ({
  useInstance: () => ({ data: { idleSignOutMinutes: minutes } }),
}));

import { IdleSignOut } from "./idle-sign-out";

const KEY = "vaultly:last-active";
const MINUTE = 60_000;
const pass = (ms: number) => act(() => void vi.advanceTimersByTime(ms));
const use = () => act(() => void window.dispatchEvent(new Event("pointermove")));

describe("IdleSignOut", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    localStorage.clear();
    minutes = 10;
  });
  afterEach(() => vi.useRealTimers());

  it("says so a minute ahead, then signs out once", () => {
    render(<IdleSignOut />);
    pass(9 * MINUTE - 1000);
    expect(screen.queryByText(/signed out within a minute/)).toBeNull();
    pass(2000);
    expect(screen.getByText(/signed out within a minute/)).toBeVisible();
    expect(signOutIdle).not.toHaveBeenCalled();
    pass(2 * MINUTE);
    expect(signOutIdle).toHaveBeenCalledOnce();
  });

  it("stays while the app is used, here or in another tab", () => {
    render(<IdleSignOut />);
    pass(9.5 * MINUTE);
    use();
    expect(screen.queryByText(/signed out within a minute/)).toBeNull();
    pass(9.5 * MINUTE);
    localStorage.setItem(KEY, String(Date.now()));
    pass(9.5 * MINUTE);
    expect(signOutIdle).not.toHaveBeenCalled();
  });

  it("ends a session left overnight, whatever moves first", () => {
    localStorage.setItem(KEY, String(Date.now() - 8 * 60 * MINUTE));
    render(<IdleSignOut />);
    use();
    expect(signOutIdle).toHaveBeenCalledOnce();
  });

  it("does nothing unless the operator asked for it", () => {
    minutes = 0;
    render(<IdleSignOut />);
    pass(24 * 60 * MINUTE);
    expect(signOutIdle).not.toHaveBeenCalled();
    expect(localStorage.getItem(KEY)).toBeNull();
  });
});
