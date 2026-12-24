import { describe, expect, it } from "vitest";
import type { DashboardInsights } from "@/types";
import { findings } from "./insights";

const NONE: DashboardInsights = {
  busyDays: [],
  exports: [],
  firstOpens: [],
  unused: [],
  unusedTotal: 0,
  mostOpened: [],
  vaults: [],
  vaultsTotal: 0,
};
const ID = "0b7f8f0e-3a51-4c55-9f0e-0f6f1f7a2b3c";
const at = new Date(2026, 11, 18, 14).toISOString();

describe("findings", () => {
  it("has none when nothing stands out", () => {
    expect(findings(NONE)).toEqual([]);
  });

  it("says what is usual, and links to the day", () => {
    const day = { actorId: ID, name: "Priya Nair", date: "2026-12-19", opened: 41 };
    const [busy, rare] = findings({
      ...NONE,
      busyDays: [
        { ...day, usual: 4 },
        { ...day, usual: 0 },
      ],
    });
    expect(busy?.title).toBe("Priya Nair opened 41 secrets");
    expect(busy?.why).toBe("Dec 19. Usually about 4 a day.");
    expect(busy?.href).toBe(`/audit-log?actor=${ID}&from=2026-12-19&to=2026-12-19`);
    expect(rare?.why).toBe("Dec 19. They rarely open any.");
  });

  it("says when an export is the first, and copes with nobody's name", () => {
    const x = { vaultId: "v", vaultName: "Payments", actorId: ID, name: "Lena Hoff", at };
    const found = findings({
      ...NONE,
      exports: [
        { ...x, first: true },
        { ...x, actorId: null, name: "", first: false },
      ],
    });
    expect(found.map((f) => f.why)).toEqual([
      "Lena Hoff, Dec 18. The first export in 90 days.",
      "Dec 18.",
    ]);
    expect(found[0]?.href).toBe("/audit-log?action=vault.exported&from=2026-12-18&to=2026-12-18");
  });

  it("names a service account's new secret, or counts them", () => {
    const f = { actorId: ID, name: "ci-deploy", label: "Bastion SSH key", at };
    const found = findings({
      ...NONE,
      firstOpens: [
        { ...f, opened: 1 },
        { ...f, opened: 3 },
      ],
    });
    expect(found.map((x) => x.title)).toEqual([
      "ci-deploy opened Bastion SSH key",
      "ci-deploy opened 3 secrets new to it",
    ]);
    // Not only opening: copying one shows its value too.
    expect(found[1]?.href).not.toContain("action=");
  });
});
