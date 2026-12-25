import { describe, expect, it } from "vitest";
import type { Vault } from "@/types";
import { forSidebar } from "./hooks";

const vault = (name: string, rest: Partial<Vault> = {}) =>
  ({ id: name, name, access: "full", ...rest }) as Vault;

// The API's order is what matters most: pinned, then changed last.
describe("forSidebar", () => {
  it("lists the first eight you can open, pinned first and then by name", () => {
    const got = forSidebar([
      vault("Zeta", { pinned: true }),
      vault("Closed", { access: "none" }),
      ...["g", "f", "e", "d", "c", "b", "a"].map((n) => vault(n)),
      vault("Left out"),
    ]);
    expect(got.map((v) => v.name)).toEqual(["Zeta", "a", "b", "c", "d", "e", "f", "g"]);
  });
});
