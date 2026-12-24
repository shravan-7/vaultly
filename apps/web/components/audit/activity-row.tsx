import Link from "next/link";
import { actionLabel, actionTone, describeEntry, resourceHref } from "@/components/audit/describe";
import { formatDateTime } from "@/lib/format";
import type { AuditEntry } from "@/types";

/** One audit log entry in a short list: when, who, what. */
export function ActivityRow({ entry: e }: { entry: AuditEntry }) {
  const href = resourceHref(e);
  const tone = actionTone(e.action);
  const label = e.resourceLabel || e.resourceType;
  const detail = describeEntry(e);
  return (
    <li className="flex flex-wrap items-baseline gap-x-3 gap-y-1 py-2.5">
      <time
        dateTime={e.createdAt}
        className="text-faint min-w-44 shrink-0 font-mono text-[13px] whitespace-nowrap tabular-nums"
      >
        {formatDateTime(e.createdAt)}
      </time>
      <span className="text-foreground truncate text-[13px] font-medium">
        {e.actorEmail || "System"}
      </span>
      <span
        title={e.action}
        className={`inline-flex h-6 items-center rounded-md border px-1.5 text-[13px] ${
          tone === "error"
            ? "border-error/30 text-error"
            : tone === "sage"
              ? "border-sage-line text-sage"
              : tone === "lav"
                ? "border-lav/30 text-lav"
                : "border-border-subtle text-muted-foreground"
        }`}
      >
        {actionLabel(e.action)}
      </span>
      <span className="text-muted-foreground min-w-0 flex-1 truncate text-[13px]">
        {href ? (
          <Link href={href} className="text-foreground font-medium underline underline-offset-2">
            {label}
          </Link>
        ) : (
          <span className="text-foreground font-medium">{label}</span>
        )}
        {detail ? <span> · {detail}</span> : null}
      </span>
    </li>
  );
}
