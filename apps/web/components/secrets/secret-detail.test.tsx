import { describe, expect, it, vi } from "vitest";
import { useState } from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import type * as Permissions from "@/lib/workspace/permissions";
import type { Permission } from "@/lib/workspace/permissions";
import type { Secret, Vault, WorkspaceRole } from "@/types";

// The role under test; useCan answers from the real permission table.
let role: WorkspaceRole = "owner";
vi.mock("@/lib/workspace/permissions", async (importOriginal) => {
  const real = await importOriginal<typeof Permissions>();
  return { ...real, useCan: () => (p: Permission) => real.can(role, p) };
});
vi.mock("@/lib/navigation", () => ({ useRouter: () => router }));
const router = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }));
let foundIn: string | null = null;
const revealField = vi.fn<(field: string) => Promise<string>>();
vi.mock("@/lib/secrets/hooks", () => {
  const mutation = {
    mutateAsync: vi.fn().mockResolvedValue({ fields: { password: "hunter2" } }),
    isPending: false,
  };
  return {
    useRevealSecret: () => mutation,
    useRevealField: () => ({ mutateAsync: revealField, isPending: false }),
    useTrashSecret: () => mutation,
    useRestoreSecret: () => mutation,
    useSecret: vi.fn(),
    useSecretOutline: () => ({ data: undefined, isLoading: false }),
    useFindSecret: () => ({ data: foundIn ? { vaultId: foundIn } : undefined, isPending: false }),
  };
});
let sharingOn = true;
vi.mock("@/lib/shares/hooks", () => ({ useShareLinksEnabled: () => sharingOn }));
vi.mock("@/lib/instance", () => ({ useTrashDays: () => 30 }));
vi.mock("@/components/shares/share-dialog", () => ({
  ShareDialog: function Dialog({ open }: { open: boolean }) {
    const [link] = useState(() => `link ${Math.random()}`);
    return open ? <p data-testid="link">{link}</p> : null;
  },
}));
vi.mock("@/components/vaults/vault-loader", () => ({
  VaultLoader: ({ children }: { children: (v: Vault) => React.ReactNode }) => children(vault),
}));
vi.mock("@/components/shares/share-link-list", () => ({
  ShareLinkList: () => <p>share links</p>,
}));
vi.mock("./place-secrets-dialog", () => ({ PlaceSecretsDialog: () => null }));
vi.mock("./favorite-button", () => ({ FavoriteButton: () => null }));
vi.mock("./secret-side", () => ({
  SecretFacts: ({ overdue }: { overdue: boolean }) => <p>{overdue ? "overdue" : "on time"}</p>,
  WhoCanOpen: () => <p>who can open it</p>,
  SecretActivity: () => <p>recent activity</p>,
}));
vi.mock("@/components/app/more-menu", () => ({
  MoreMenu: ({ items }: { items: { label: string }[] }) =>
    items.map((i) => (
      <button key={i.label} type="button">
        {i.label}
      </button>
    )),
}));
vi.mock("./version-history", () => ({ VersionHistory: () => null }));
vi.mock("./extend-secret-dialog", () => ({ ExtendSecretDialog: () => null }));

import { useSecret } from "@/lib/secrets/hooks";
import { SecretDetail, SecretView } from "./secret-detail";

const vault: Vault = {
  id: "v1",
  workspaceId: "w1",
  name: "Production",
  description: "",
  secretCount: 1,
  access: "full",
  createdBy: "u1",
  createdAt: "2026-12-01T00:00:00Z",
  updatedAt: "2026-12-01T00:00:00Z",
};

const secret = (status: Secret["status"] = "active"): Secret => ({
  id: "s1",
  vaultId: "v1",
  workspaceId: "w1",
  type: "password",
  label: "Prod DB",
  description: "",
  tags: [],
  environmentTag: "production",
  status,
  expiresAt: null,
  expiringSoon: false,
  rotateEveryDays: null,
  rotatedAt: "2026-12-01T00:00:00Z",
  rotationDueAt: null,
  currentVersionNumber: 1,
  fields: null,
  customFields: null,
  createdBy: "u1",
  createdAt: "2026-12-01T00:00:00Z",
  updatedAt: "2026-12-01T00:00:00Z",
});

function controlsFor(as: WorkspaceRole, status: Secret["status"] = "active") {
  role = as;
  const { unmount } = render(<SecretView vault={vault} secret={secret(status)} />);
  const shown = {
    reveal: !!screen.queryByRole("button", { name: "Reveal" }),
    edit: !!screen.queryByRole("link", { name: "Edit" }),
    share: !!screen.queryByRole("button", { name: "Share" }),
    trash: !!screen.queryByRole("button", { name: "Delete" }),
    restore: !!screen.queryByRole("button", { name: "Restore" }),
    shareLinks: !!screen.queryByText("share links"),
    whoCanOpen: !!screen.queryByText("who can open it"),
    activity: !!screen.queryByText("recent activity"),
  };
  unmount();
  return shown;
}

// Slice 2.4: each role sees exactly the actions the matrix gives it
// (ADR-042); the API refuses the rest anyway.
describe("secret page controls by role", () => {
  it("owner and admin see everything", () => {
    for (const r of ["owner", "admin"] as const) {
      expect(controlsFor(r)).toEqual({
        reveal: true,
        edit: true,
        share: true,
        trash: true,
        restore: false,
        shareLinks: true,
        whoCanOpen: true,
        activity: true,
      });
    }
  });

  it("a member can reveal, edit and share, but not trash", () => {
    expect(controlsFor("member")).toEqual({
      reveal: true,
      edit: true,
      share: true,
      trash: false,
      restore: false,
      shareLinks: true,
      whoCanOpen: false,
      activity: false,
    });
  });

  it("nobody can share with share links off, but existing ones stay listed", () => {
    sharingOn = false;
    const shown = controlsFor("owner");
    sharingOn = true;
    expect(shown.share).toBe(false);
    expect(shown.shareLinks).toBe(true);
  });

  it("a viewer sees no reveal, edit, share or trash control", () => {
    expect(controlsFor("viewer")).toEqual({
      reveal: false,
      edit: false,
      share: false,
      trash: false,
      restore: false,
      shareLinks: false,
      whoCanOpen: false,
      activity: false,
    });
  });

  it("only admins and the owner restore from the trash", () => {
    expect(controlsFor("admin", "trashed").restore).toBe(true);
    expect(controlsFor("member", "trashed").restore).toBe(false);
  });
});

// Slice 5.3: an amber banner in the last 7 days, the red one after expiry,
// each with Extend for people who can edit.
describe("expiry banners", () => {
  const banner = (as: WorkspaceRole, over: Partial<Secret>) => {
    role = as;
    const { unmount } = render(<SecretView vault={vault} secret={{ ...secret(), ...over }} />);
    const shown = {
      text: screen
        .getAllByRole("status")
        .map((s) => s.textContent)
        .join(""),
      extend: !!screen.queryByRole("button", { name: "Extend" }),
    };
    unmount();
    return shown;
  };

  it("warns of an expiry within a week, with Extend for editors only", () => {
    const soon = { expiringSoon: true, expiresAt: "2026-12-20T00:00:00Z" };
    expect(banner("member", soon)).toMatchObject({ extend: true });
    expect(banner("member", soon).text).toMatch(/^Expires on .*Extend or rotate it/);
    expect(banner("viewer", soon).extend).toBe(false);
  });

  it("asks for a new value once one is due, of editors only", () => {
    role = "owner";
    const due = { ...secret(), rotateEveryDays: 30, rotationDueAt: "2026-01-01T00:00:00Z" };
    const page = render(<SecretView vault={vault} secret={due} />);
    expect(screen.getByText(/^Due to change on/)).toBeVisible();
    expect(screen.getByRole("link", { name: "Change it" })).toBeVisible();
    page.unmount();
    role = "viewer";
    const later = render(<SecretView vault={vault} secret={due} />);
    expect(screen.queryByRole("link", { name: "Change it" })).toBeNull();
    later.unmount();
    render(<SecretView vault={vault} secret={{ ...due, rotationDueAt: "2099-01-01T00:00:00Z" }} />);
    expect(screen.queryByText(/^Due to change on/)).toBeNull();
    expect(screen.getByText("on time")).toBeVisible();
  });

  it("says a far-off expiry nothing, and an expired secret that it expired", () => {
    expect(banner("owner", { expiresAt: "2027-06-01T00:00:00Z" }).text).toBe("");
    const expired = banner("owner", { status: "expired", expiresAt: "2026-12-01T00:00:00Z" });
    expect(expired.text).toMatch(/expired on/);
    expect(expired.extend).toBe(true);
  });
});

// Slice 10.5: someone else's new version arrives while the page is open.
describe("a new version under an open page", () => {
  const show = (version: number) =>
    vi.mocked(useSecret).mockReturnValue({
      data: { ...secret(), currentVersionNumber: version },
      isPending: false,
      isError: false,
      isLoadingError: false,
    } as ReturnType<typeof useSecret>);

  it("hides the values, and leaves a link that's shown once alone", async () => {
    role = "owner";
    show(1);
    const page = render(<SecretDetail vaultId="v1" secretId="s1" />);
    fireEvent.click(screen.getByRole("button", { name: "Reveal" }));
    expect(await screen.findByText(/^Open\./)).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Share" }));
    const link = screen.getByTestId("link").textContent;

    show(2);
    page.rerender(<SecretDetail vaultId="v1" secretId="s1" />);
    expect(screen.getByRole("heading", { name: "Values" })).toBeVisible();
    expect(screen.getByTestId("link")).toHaveTextContent(link ?? "none");
  });
});

// ADR-088: an address from before a secret was moved.
describe("a secret that isn't in this vault", () => {
  const missing = () =>
    vi.mocked(useSecret).mockReturnValue({
      data: undefined,
      isPending: false,
      isError: true,
      isLoadingError: true,
      error: { response: { data: { error: { code: "not_found" } } } },
    } as unknown as ReturnType<typeof useSecret>);

  it("leads to the vault it's in now", () => {
    missing();
    foundIn = "v2";
    render(<SecretDetail vaultId="v1" secretId="s1" />);
    expect(router.replace).toHaveBeenCalledWith("/vaults/v2/secrets/s1");
    expect(screen.queryByText("Secret not found")).toBeNull();
  });

  it("says so when it's nowhere the reader can open", () => {
    missing();
    foundIn = null;
    router.replace.mockClear();
    render(<SecretDetail vaultId="v1" secretId="s1" />);
    expect(screen.getByText("Secret not found")).toBeVisible();
    expect(router.replace).not.toHaveBeenCalled();
  });
});
