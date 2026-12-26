import { describe, expect, it } from "vitest";
import type { AuditEntry } from "@/types";
import { inRuns } from "./runs";

const entry = (id: string, over: Partial<AuditEntry> = {}) =>
  ({
    id,
    actorId: "u1",
    actorEmail: "ana@example.com",
    action: "secret.viewed",
    resourceType: "secret",
    resourceId: "s1",
    resourceLabel: "Router",
    metadata: {},
    createdAt: "2026-12-26T10:00:00Z",
    ...over,
  }) as AuditEntry;

describe("inRuns", () => {
  it("counts what repeats the entry before it, under the newest", () => {
    const runs = inRuns([entry("3"), entry("2"), entry("1")]);
    expect(runs.map((r) => [r.entry.id, r.times])).toEqual([["3", 3]]);
  });

  it("keeps apart another person, another thing and what came between", () => {
    const runs = inRuns([
      entry("5"),
      entry("4", { actorId: "u2" }),
      entry("3"),
      entry("2", { resourceId: "s2" }),
      entry("1", { action: "secret.updated", resourceId: "s2" }),
    ]);
    expect(runs.map((r) => r.times)).toEqual([1, 1, 1, 1, 1]);
  });
});
