import { When } from "@/components/app/when";
import { useTellingEmail } from "@/lib/audit/hooks";
import type { AuditEntry } from "@/types";
import { EntryText } from "./entry-text";
import { sentence } from "./sentence";

/** One audit log entry in a short list: what happened, and when. */
export function ActivityRow({ entry: e, times = 1 }: { entry: AuditEntry; times?: number }) {
  const tellingEmail = useTellingEmail();
  const detail = [
    tellingEmail(e.actorId, e.actorEmail),
    sentence(e).detail,
    times > 1 && `${times} times`,
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <li className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5 py-3 text-base">
      <p className="min-w-0 flex-1 basis-60 break-words">
        <EntryText entry={e} />
        {detail && <span className="text-muted-foreground"> · {detail}</span>}
      </p>
      <When at={e.createdAt} className="text-muted-foreground shrink-0 text-sm tabular-nums" />
    </li>
  );
}
