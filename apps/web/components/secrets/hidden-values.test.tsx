import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";

const revealField = vi.fn<(field: string) => Promise<string>>();
vi.mock("@/lib/secrets/hooks", () => ({
  useRevealField: () => ({ mutateAsync: revealField, isPending: false }),
}));
const copySecret = vi.fn(async (text: string | Promise<string>) => void (await text));
vi.mock("@/lib/clipboard", () => ({
  copySecret: (text: string | Promise<string>) => copySecret(text),
  forgetCopiedSecret: vi.fn(),
}));

import { secretTypeSpec } from "@/lib/secrets/types";
import type { OutlineField } from "@/types";
import { HiddenValues } from "./hidden-values";

const draw = (canOpen = true, outline?: OutlineField[]) =>
  render(
    <HiddenValues
      vaultId="v1"
      secretId="s1"
      spec={secretTypeSpec("password")}
      canOpen={canOpen}
      outline={outline}
      hideAfterMs={1000}
    />,
  );

describe("HiddenValues", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    revealField.mockImplementation(async (field) => `${field}-value`);
  });
  afterEach(() => vi.useRealTimers());

  it("copies one field without drawing it", async () => {
    draw();
    await act(async () => fireEvent.click(screen.getByRole("button", { name: "Copy Password" })));
    expect(revealField).toHaveBeenCalledExactlyOnceWith("password");
    expect(await copySecret.mock.calls[0]?.[0]).toBe("password-value");
    expect(screen.queryByText("password-value")).toBeNull();
    expect(screen.getByText(/It leaves the clipboard in a minute/)).toBeInTheDocument();
  });

  it("shows one field, and hides it again after a while", async () => {
    draw();
    await act(async () => fireEvent.click(screen.getByRole("button", { name: "Show Password" })));
    expect(screen.getByText("password-value")).toBeVisible();
    expect(revealField).toHaveBeenCalledOnce();
    act(() => void vi.advanceTimersByTime(1000));
    expect(screen.queryByText("password-value")).toBeNull();
  });

  it("shows what isn't secret, and only the fields that are filled in", () => {
    draw(true, [
      { name: "username", custom: false, value: "ops" },
      { name: "password", custom: false, value: null },
      { name: "url", custom: false, value: "example.com/login" },
      { name: "Recovery code", custom: true, value: null },
    ]);
    expect(screen.getByText("ops")).toBeVisible();
    expect(screen.queryByRole("button", { name: "Show Username" })).toBeNull();
    expect(screen.getByRole("link", { name: "Open website" })).toHaveAttribute(
      "href",
      "https://example.com/login",
    );
    expect(screen.queryByText("Notes")).toBeNull();
    expect(screen.getByRole("button", { name: "Copy Recovery code" })).toBeVisible();
    expect(screen.getAllByLabelText("hidden")).toHaveLength(2);
    expect(revealField).not.toHaveBeenCalled();
  });

  it("offers neither to someone who can't open values", () => {
    draw(false);
    expect(screen.queryByRole("button")).toBeNull();
  });
});
