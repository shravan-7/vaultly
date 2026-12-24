"use client";

import type { ReactNode } from "react";
import { Modal, buttonStyles } from "@/components/app";
import type { AuditFilterState } from "@/lib/audit/filters";
import { useNameOf } from "@/lib/audit/hooks";
import { formatDateTime } from "@/lib/format";
import { shownEmail } from "@/lib/service-accounts/identity";
import type { AuditEntry } from "@/types";
import { describeEntry } from "./describe";
import { EntryText } from "./entry-text";

/** All that's recorded of one entry, and ways to follow who or what it's about. */
export function EntryDialog({
  entry: e,
  onClose,
  onFollow,
}: {
  entry: AuditEntry;
  onClose: () => void;
  onFollow: (filters: Partial<AuditFilterState>) => void;
}) {
  const nameOf = useNameOf();
  const details = describeEntry(e);
  const person = e.resourceType === "member";
  return (
    <Modal open onOpenChange={(open) => !open && onClose()} title="Audit log entry">
      <p className="text-[14px] leading-relaxed break-words">
        <EntryText entry={e} />
      </p>
      <dl className="divide-border-subtle mt-4 divide-y text-[13px]">
        <Fact name="When">{formatDateTime(e.createdAt)}</Fact>
        {e.actorEmail && <Fact name="Who">{shownEmail(e.actorEmail)}</Fact>}
        {details && <Fact name="Details">{details}</Fact>}
        {e.ipAddress && <Fact name="From">{e.ipAddress}</Fact>}
        {e.userAgent && <Fact name="With">{e.userAgent}</Fact>}
        <Fact name="Recorded as">
          <code>{e.action}</code>
        </Fact>
      </dl>
      <div className="mt-5 flex flex-wrap gap-2">
        {e.actorId && (
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => onFollow({ actorId: e.actorId ?? "" })}
          >
            All by {nameOf(e.actorId, e.actorEmail)}
          </button>
        )}
        {e.resourceId && e.resourceType !== "workspace" && (
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() =>
              onFollow(
                person
                  ? { subjectId: e.resourceId ?? "" }
                  : e.resourceType === "vault"
                    ? { vaultId: e.resourceId ?? "" }
                    : { itemId: e.resourceId ?? "" },
              )
            }
          >
            All about {person ? nameOf(e.resourceId, e.resourceLabel) : e.resourceLabel || "this"}
          </button>
        )}
      </div>
    </Modal>
  );
}

function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[96px_minmax(0,1fr)] gap-4 py-2">
      <dt className="text-muted-foreground">{name}</dt>
      <dd className="text-foreground break-words">{children}</dd>
    </div>
  );
}
