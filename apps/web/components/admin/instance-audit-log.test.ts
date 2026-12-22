import { describe, expect, it } from "vitest";
import { describeInstanceEntry } from "./instance-audit-log";

const entry = {
  id: "1",
  actor: "system",
  actorId: null,
  action: "user.disabled",
  targetUserId: null,
  targetEmail: "ada@example.com",
  metadata: {},
  createdAt: "2026-12-22T10:00:00Z",
};

describe("describeInstanceEntry", () => {
  it("names who did what to whom", () => {
    expect(describeInstanceEntry({ ...entry, actor: "operator" })).toBe(
      "operator disabled ada@example.com",
    );
    expect(describeInstanceEntry({ ...entry, targetEmail: "" })).toBe(
      "system disabled an account since deleted",
    );
  });

  it("describes what happened to the audit log itself, without an account", () => {
    const purged = {
      ...entry,
      action: "audit_log.purged",
      targetEmail: "",
      metadata: { entries: 1200, before: "2026-09-22T10:00:00+00:00" },
    };
    expect(describeInstanceEntry(purged)).toMatch(
      /^1,200 audit entries from before .*2026.* deleted: past the retention$/,
    );
    expect(
      describeInstanceEntry({ ...entry, action: "audit_stream.disabled", targetEmail: "" }),
    ).toBe("Audit log streaming turned off");
  });
});
