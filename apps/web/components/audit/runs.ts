import type { AuditEntry } from "@/types";
import { sentence } from "./sentence";

/** The same thing done several times in a row, by the newest of them. */
export interface Run {
  entry: AuditEntry;
  times: number;
}

const sameAs = (a: AuditEntry, b: AuditEntry) =>
  a.actorId === b.actorId &&
  a.action === b.action &&
  a.resourceType === b.resourceType &&
  a.resourceId === b.resourceId &&
  sentence(a).detail === sentence(b).detail;

/**
 * For a short list, where one busy hour would fill every line: entries in
 * order, with those that repeat the one before counted on its line. The audit
 * log itself lists each.
 */
export function inRuns(entries: AuditEntry[]): Run[] {
  const runs: Run[] = [];
  for (const entry of entries) {
    const last = runs.at(-1);
    if (last && sameAs(last.entry, entry)) last.times += 1;
    else runs.push({ entry, times: 1 });
  }
  return runs;
}
