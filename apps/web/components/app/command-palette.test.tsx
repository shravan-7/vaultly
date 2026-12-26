import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { can, type Permission } from "@/lib/workspace/permissions";
import type { SecretAtHand, WorkspaceRole } from "@/types";

let role: WorkspaceRole = "member";
const push = vi.hoisted(() => vi.fn());
vi.mock("@/lib/navigation", () => ({
  useRouter: () => ({ push }),
  usePathname: () => "/dashboard",
}));
vi.mock("@/lib/auth", () => ({
  useSession: () => ({ logout: vi.fn(), logoutEverywhere: vi.fn(), user: null }),
}));
vi.mock("@/lib/workspace/permissions", async (original) => ({
  ...(await original<object>()),
  useCan: () => (p: Permission) => can(role, p),
}));
vi.mock("@/lib/shares/hooks", () => ({ useShareLinksEnabled: () => true }));
const secret = (id: string, label: string): SecretAtHand => ({
  id,
  label,
  vaultId: "v1",
  vaultName: "Production",
  type: "password",
});
let found: { data?: { results: SecretAtHand[]; nextCursor: null }; isLoading: boolean };
vi.mock("@/lib/secrets/hooks", () => ({
  useSecretSearch: () => ({ isPlaceholderData: false, ...found }),
  useSecretsAtHand: () => ({
    data: { favorites: [secret("a", "AWS")], recent: [secret("a", "AWS"), secret("b", "Router")] },
  }),
}));
vi.mock("@/lib/vaults/hooks", () => ({ useVaults: () => ({ data: { vaults: [] } }) }));
const revealField = vi.hoisted(() => vi.fn(async () => "hunter2"));
vi.mock("@/services/secrets", () => ({ secretService: { revealField } }));
const copySecret = vi.hoisted(() => vi.fn(async () => {}));
vi.mock("@/lib/clipboard", () => ({ copySecret, forgetCopiedSecret: vi.fn() }));

import { CommandPalette, openCommandPalette } from "./command-palette";

const names = () => screen.getAllByRole("option").map((o) => o.textContent);
const open = () => {
  const view = render(<CommandPalette />);
  act(() => openCommandPalette());
  return { ...view, field: screen.getByRole("combobox") };
};
const type = async (field: HTMLElement, value: string) => {
  fireEvent.change(field, { target: { value } });
  await act(async () => void vi.advanceTimersByTime(250));
};

describe("CommandPalette", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    role = "member";
    found = {
      data: { results: [secret("c", "Audit portal")], nextCursor: null },
      isLoading: false,
    };
    return () => void vi.useRealTimers();
  });

  it("opens on the favorites and the recent secrets, each once, then what can be made", () => {
    open();
    expect(names().slice(0, 4)).toEqual([
      "AWSProduction",
      "RouterProduction",
      "New secret",
      "Ask for a secret",
    ]);
    expect(names()).not.toContain("Invite people");
  });

  it("puts a matching secret before the pages", async () => {
    role = "owner";
    const { field } = open();
    await type(field, "audit");
    expect(names()[0]).toBe("Audit portalProduction");
    expect(names()).toContain("Audit log");
  });

  it("waits for the secrets when Enter comes first", async () => {
    found = { isLoading: true };
    const { field, rerender } = open();
    await type(field, "audit");
    fireEvent.keyDown(field, { key: "Enter" });
    expect(push).not.toHaveBeenCalled();
    found = {
      data: { results: [secret("c", "Audit portal")], nextCursor: null },
      isLoading: false,
    };
    rerender(<CommandPalette />);
    fireEvent.mouseMove(screen.getAllByRole("option")[0] as HTMLElement);
    await act(async () => {});
    expect(push).toHaveBeenCalledExactlyOnceWith("/vaults/v1/secrets/c");
  });

  it("copies the highlighted secret, for those who may open it", async () => {
    const { field, unmount } = open();
    await act(async () => fireEvent.keyDown(field, { key: "c", ctrlKey: true }));
    expect(revealField).toHaveBeenCalledExactlyOnceWith("v1", "a", "password");
    expect(copySecret).toHaveBeenCalledOnce();
    unmount();

    role = "viewer";
    const viewer = open();
    await act(async () => fireEvent.keyDown(viewer.field, { key: "c", ctrlKey: true }));
    expect(copySecret).toHaveBeenCalledOnce();
  });
});
