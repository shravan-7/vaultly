import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import type * as Permissions from "@/lib/workspace/permissions";
import type { Permission } from "@/lib/workspace/permissions";
import { PartlyDone } from "@/lib/secrets/by-vault";
import type { Secret, SecretBulkInput, WorkspaceRole } from "@/types";

let role: WorkspaceRole = "owner";
vi.mock("@/lib/workspace/permissions", async (importOriginal) => {
  const real = await importOriginal<typeof Permissions>();
  return { ...real, useCan: () => (p: Permission) => real.can(role, p) };
});
const bulk = vi.hoisted(() =>
  vi.fn<(input: Omit<SecretBulkInput, "secretIds"> & { secrets: Secret[] }) => Promise<string[]>>(),
);
vi.mock("@/lib/secrets/hooks", () => ({
  useBulkSecrets: () => ({ mutateAsync: bulk, isPending: false }),
  useWorkspaceTags: () => ({ data: [] }),
}));
vi.mock("@/lib/instance", () => ({ useTrashDays: () => 30 }));
vi.mock("@/lib/vaults/hooks", () => ({
  useAllVaults: () => ({
    data: [
      { id: "v1", name: "Production", access: "full" },
      { id: "v2", name: "Staging", access: "granted" },
      { id: "v3", name: "Locked", access: "none" },
    ],
    isPending: false,
    isError: false,
  }),
}));

import { BulkBar } from "./bulk-bar";

const vault = { id: "v1", name: "Production" };
const secrets = (n: number, over: Partial<Secret> = {}) =>
  Array.from({ length: n }, (_, i) => ({
    id: `s${i}`,
    vaultId: "v1",
    label: `Secret ${i}`,
    status: "active",
    tags: ["old"],
    ...over,
  })) as Secret[];
const onDone = vi.fn();
/** What was asked for, the secrets by id. */
const asked = () => {
  const { secrets: sent = [], ...input } = bulk.mock.lastCall?.[0] ?? {};
  return { ...input, secretIds: sent.map((s) => s.id) };
};
const show = (selected: Secret[]) =>
  render(<BulkBar vault={vault} selected={selected} onDone={onDone} />);
const buttons = () => screen.getAllByRole("button").map((b) => b.textContent);
const options = () => screen.getAllByRole("option").map((o) => o.textContent);

beforeEach(() => {
  role = "owner";
  bulk.mockReset().mockResolvedValue(["s0"]);
  onDone.mockReset();
});

describe("BulkBar", () => {
  it("offers what the role may do", () => {
    const page = show(secrets(2));
    expect(buttons()).toEqual(["Move or copy", "Tags", "Extend", "Delete", "Clear"]);
    page.unmount();
    role = "member";
    show(secrets(2));
    expect(buttons()).toEqual(["Copy", "Tags", "Extend", "Clear"]);
  });

  it("only restores what's in the trash, and nothing for a mix or too many", async () => {
    const mixed = show([...secrets(1), ...secrets(1, { id: "t", status: "trashed" })]);
    expect(buttons()).toEqual(["Clear"]);
    mixed.unmount();
    const many = show(secrets(101));
    expect(screen.getByRole("status")).toHaveTextContent("up to 100 at a time");
    expect(buttons()).toEqual(["Clear"]);
    many.unmount();
    show(secrets(2, { status: "trashed" }));
    fireEvent.click(screen.getByRole("button", { name: "Restore" }));
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(asked()).toEqual({ action: "restore", secretIds: ["s0", "s1"] });
  });

  it("moves only to another vault the person can open; a copy may stay", async () => {
    show(secrets(2));
    fireEvent.click(screen.getByRole("button", { name: "Move or copy" }));
    expect(options()).toEqual(["Choose a vault", "Staging"]);
    fireEvent.click(screen.getByRole("button", { name: "Move" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Choose a vault.");
    expect(bulk).not.toHaveBeenCalled();
    fireEvent.click(screen.getByLabelText("Copy"));
    expect(options()).toEqual(["Choose a vault", "Production (this vault)", "Staging"]);
    fireEvent.change(screen.getByLabelText("To vault"), { target: { value: "v2" } });
    fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(asked()).toEqual({
      action: "copy",
      secretIds: ["s0", "s1"],
      toVaultId: "v2",
    });
  });

  it("keeps the dialog and the selection when a change is refused", async () => {
    bulk.mockRejectedValue({ response: { data: { error: { message: "Secret 1: no" } } } });
    show(secrets(2));
    fireEvent.click(screen.getByRole("button", { name: "Tags" }));
    fireEvent.click(screen.getByLabelText("old"));
    fireEvent.click(screen.getByRole("button", { name: "Save tags" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Secret 1: no");
    expect(asked()).toEqual({
      action: "tag",
      secretIds: ["s0", "s1"],
      addTags: [],
      removeTags: ["old"],
    });
    expect(onDone).not.toHaveBeenCalled();
  });

  it("moves secrets of several vaults, and leaves those there already", async () => {
    const mixed = [...secrets(2), ...secrets(1, { id: "x", vaultId: "v2" })];
    render(<BulkBar selected={mixed} onDone={onDone} />);
    fireEvent.click(screen.getByRole("button", { name: "Move or copy" }));
    expect(options()).toEqual(["Choose a vault", "Production", "Staging"]);
    fireEvent.change(screen.getByLabelText("To vault"), { target: { value: "v2" } });
    fireEvent.click(screen.getByRole("button", { name: "Move" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith(["s0", "s1", "x"]));
    expect(asked()).toEqual({ action: "move", secretIds: ["s0", "s1"], toVaultId: "v2" });
  });

  it("unticks only what was done when a later vault's fail", async () => {
    const refused = { response: { data: { error: { message: "No access" } } } };
    bulk.mockRejectedValue(new PartlyDone(["s0"], refused));
    show(secrets(2));
    fireEvent.click(screen.getByRole("button", { name: "Tags" }));
    fireEvent.click(screen.getByLabelText("old"));
    fireEvent.click(screen.getByRole("button", { name: "Save tags" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "1 is done, the others aren't. No access",
    );
    expect(onDone).toHaveBeenCalledExactlyOnceWith(["s0"]);
  });
});
