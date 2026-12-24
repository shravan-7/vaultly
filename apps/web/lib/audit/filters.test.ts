import { describe, expect, it } from "vitest";
import { NO_AUDIT_FILTERS, parseAuditFilters, serializeAuditFilters } from "./filters";

describe("audit filters in the URL", () => {
  it("come back as they went", () => {
    const f = {
      actorId: "0b6f1c1e-3a52-4c6e-9d6c-0d6b7f1f2a3b",
      action: "secret.created",
      resourceType: "secret",
      vaultId: "1b6f1c1e-3a52-4c6e-9d6c-0d6b7f1f2a3b",
      itemId: "2b6f1c1e-3a52-4c6e-9d6c-0d6b7f1f2a3b",
      subjectId: "3b6f1c1e-3a52-4c6e-9d6c-0d6b7f1f2a3b",
      fromDate: "2026-01-31",
      toDate: "2026-02-01",
    };
    expect(parseAuditFilters(serializeAuditFilters(f))).toEqual(f);
    expect(serializeAuditFilters(NO_AUDIT_FILTERS).toString()).toBe("");
  });

  it("drop what isn't one", () => {
    const bad = new URLSearchParams("actor=me&action=nope&resource=x&from=2026-99-99&to=soon");
    expect(parseAuditFilters(bad)).toEqual(NO_AUDIT_FILTERS);
  });
});
