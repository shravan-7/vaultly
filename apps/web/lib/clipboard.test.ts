import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/components/app/toast", () => ({
  toast: { info: vi.fn(), error: vi.fn(), offer: vi.fn() },
}));

import { toast } from "@/components/app/toast";
import { CLEAR_AFTER_MS, copySecret, forgetCopiedSecret } from "./clipboard";

let held = "";
let focused = true;
let readState = "prompt";

describe("copySecret", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    held = "";
    focused = true;
    readState = "prompt";
    vi.spyOn(document, "hasFocus").mockImplementation(() => focused);
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: {
        writeText: async (text: string) => void (held = text),
        readText: async () => held,
      },
    });
    Object.defineProperty(navigator, "permissions", {
      configurable: true,
      value: { query: async () => ({ state: readState }) },
    });
  });
  afterEach(() => {
    forgetCopiedSecret();
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  const leave = () => {
    focused = false;
    window.dispatchEvent(new Event("blur"));
  };
  const comeBack = async () => {
    focused = true;
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(0);
  };

  it("clears the value after a minute, and no sooner", async () => {
    await copySecret(Promise.resolve("hunter2"));
    await vi.advanceTimersByTimeAsync(CLEAR_AFTER_MS - 1);
    expect(held).toBe("hunter2");
    await vi.advanceTimersByTimeAsync(1);
    expect(held).toBe("");
    expect(toast.info).toHaveBeenCalledOnce();
  });

  it("starts the minute again with the next value", async () => {
    await copySecret("one");
    await vi.advanceTimersByTimeAsync(CLEAR_AFTER_MS - 1);
    await copySecret("two");
    await vi.advanceTimersByTimeAsync(CLEAR_AFTER_MS - 1);
    expect(held).toBe("two");
    await vi.advanceTimersByTimeAsync(1);
    expect(held).toBe("");
  });

  it("leaves alone what was copied on the page since", async () => {
    await copySecret("hunter2");
    held = "a paragraph";
    document.dispatchEvent(new Event("copy"));
    await vi.advanceTimersByTimeAsync(CLEAR_AFTER_MS);
    expect(held).toBe("a paragraph");
  });

  it("after a trip elsewhere, asks rather than clear what may not be ours", async () => {
    await copySecret("hunter2");
    leave();
    held = "copied elsewhere";
    await vi.advanceTimersByTimeAsync(CLEAR_AFTER_MS * 5);
    expect(toast.offer).not.toHaveBeenCalled();
    await comeBack();
    expect(held).toBe("copied elsewhere");
    expect(toast.offer).toHaveBeenCalledOnce();
    vi.mocked(toast.offer).mock.calls[0]?.[2].onClick();
    await vi.advanceTimersByTimeAsync(0);
    expect(held).toBe("");
  });

  it("where the browser lets it look, clears only its own value", async () => {
    readState = "granted";
    await copySecret("hunter2");
    leave();
    await vi.advanceTimersByTimeAsync(CLEAR_AFTER_MS);
    await comeBack();
    expect(held).toBe("");

    await copySecret("hunter2");
    leave();
    held = "copied elsewhere";
    await vi.advanceTimersByTimeAsync(CLEAR_AFTER_MS);
    await comeBack();
    expect(held).toBe("copied elsewhere");
    expect(toast.offer).not.toHaveBeenCalled();
  });

  it("where only a click may clear it, offers that", async () => {
    await copySecret("hunter2");
    const { clipboard } = navigator;
    const write = vi
      .spyOn(clipboard, "writeText")
      .mockRejectedValueOnce(new Error("NotAllowedError"));
    await vi.advanceTimersByTimeAsync(CLEAR_AFTER_MS);
    expect(held).toBe("hunter2");
    expect(toast.error).not.toHaveBeenCalled();
    vi.mocked(toast.offer).mock.calls[0]?.[2].onClick();
    await vi.advanceTimersByTimeAsync(0);
    expect(write).toHaveBeenCalledTimes(2);
    expect(held).toBe("");
  });

  it("copies nothing when the value can't be had", async () => {
    await expect(copySecret(Promise.reject(new Error("no")))).rejects.toThrow("no");
    expect(held).toBe("");
  });
});
