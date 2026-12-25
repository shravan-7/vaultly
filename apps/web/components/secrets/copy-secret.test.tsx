import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import type { OutlineField } from "@/types";

const revealField = vi.fn<(field: string) => Promise<string>>();
let outline: OutlineField[] = [];
vi.mock("@/lib/secrets/hooks", () => ({
  useRevealField: () => ({ mutateAsync: revealField }),
  useSecretOutline: (_v: string, _s: string, enabled: boolean) => ({
    data: enabled ? outline : undefined,
  }),
}));
const copied: string[] = [];
vi.mock("@/lib/clipboard", () => ({
  copySecret: async (text: string | Promise<string>) => void copied.push(await text),
  forgetCopiedSecret: vi.fn(),
}));

import { CopySecret } from "./copy-secret";

const press = async (el: HTMLElement) => act(async () => fireEvent.click(el));

describe("CopySecret", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    copied.length = 0;
    revealField.mockImplementation(async (field) => `${field}-value`);
  });

  it("copies the main value, and offers the rest in the menu", async () => {
    outline = [
      { name: "username", custom: false, value: "ops" },
      { name: "password", custom: false, value: null },
      { name: "url", custom: false, value: "https://example.com" },
      { name: "notes", custom: false, value: null },
      { name: "PIN", custom: true, value: null },
    ];
    render(<CopySecret secret={{ id: "s1", vaultId: "v1", type: "password", label: "Router" }} />);
    await press(screen.getByRole("button", { name: "Copy password of Router" }));
    expect(copied).toEqual(["password-value"]);

    await press(screen.getByRole("button", { name: "More to copy from Router" }));
    expect(screen.getAllByRole("menuitem").map((i) => i.textContent)).toEqual([
      "Copy username",
      "Copy password",
      "Copy URL",
      "Copy PIN",
      "Open website",
    ]);
    await press(screen.getByRole("menuitem", { name: "Copy PIN" }));
    expect(copied).toEqual(["password-value", "PIN-value"]);
  });

  it("puts a connection string together from one opened field", async () => {
    outline = [
      { name: "host", custom: false, value: "db" },
      { name: "port", custom: false, value: "5432" },
      { name: "password", custom: false, value: null },
    ];
    render(<CopySecret secret={{ id: "s1", vaultId: "v1", type: "db_credential", label: "DB" }} />);
    await press(screen.getByRole("button", { name: "More to copy from DB" }));
    await press(screen.getByRole("menuitem", { name: "Copy connection string" }));
    expect(copied).toEqual(["postgresql://:password-value@db:5432"]);
    expect(revealField).toHaveBeenCalledExactlyOnceWith("password");
  });
});
