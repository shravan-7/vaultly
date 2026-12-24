"use client";

import { useState, type ReactNode } from "react";
import { LoadError, buttonStyles } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { useDashboardAttention } from "@/lib/dashboard/hooks";
import { nameSome } from "@/lib/dashboard/due";
import { relativeDays } from "@/lib/format";
import { useSecretHealth } from "@/lib/secrets/hooks";
import { useMembers } from "@/lib/workspace/hooks";
import type { Workspace } from "@/types";
import { Card, CardLink, cardList, compact } from "./card";

/**
 * SecurityPanel - how the workspace is kept, as counts of what's done
 *
 * No score: "7 of 9 people" says what to do next, and 82/100 doesn't. Weak and
 * reused values are looked for only when asked, since the API opens every
 * value for it and records that it did (ADR-089).
 */
export function SecurityPanel({
  workspace,
  className,
}: {
  workspace: Workspace;
  className?: string;
}) {
  const attention = useDashboardAttention();
  const members = useMembers(workspace.id);
  const upkeep = attention.data?.upkeep;
  const without = (members.data ?? []).filter((m) => !m.twoFactorEnabled);

  return (
    <Card title="Security" {...(className ? { className } : {})}>
      {attention.isLoadingError || members.isLoadingError ? (
        <LoadError
          what="the security counts"
          onRetry={() => {
            if (attention.isLoadingError) void attention.refetch();
            if (members.isLoadingError) void members.refetch();
          }}
        />
      ) : !upkeep || !members.data ? (
        <Loading className="bg-muted h-64 rounded-lg" />
      ) : (
        <ul className={cardList}>
          <Share
            title="Changed on time"
            n={upkeep.reminded - upkeep.overdue}
            of={upkeep.reminded}
            none="No secret has a reminder to change it."
            note={upkeep.overdue === 0 ? "None overdue" : `${upkeep.overdue} overdue`}
            {...(upkeep.overdue > 0 && {
              more: <CardLink href="/secret-health">See them</CardLink>,
            })}
          />
          <Share
            title="Expiry or reminder set"
            n={upkeep.planned}
            of={upkeep.credentials}
            none="No secrets yet."
            note={
              upkeep.planned === upkeep.credentials
                ? "Every one has a date"
                : `${upkeep.credentials - upkeep.planned} with neither`
            }
          />
          <Share
            title="People with a second factor"
            n={members.data.length - without.length}
            of={members.data.length}
            none=""
            note={
              without.length === 0
                ? "Everyone"
                : `Missing: ${nameSome(without.map((m) => m.fullName || m.email))}`
            }
            {...(without.length > 0 && {
              more: <CardLink href="/settings/members">See people</CardLink>,
            })}
          />
          <ValueCheck checkedAt={attention.data?.healthCheckedAt ?? null} />
        </ul>
      )}
    </Card>
  );
}

/** "7 of 9", as words and a bar. */
function Share({
  title,
  n,
  of,
  none,
  note,
  more,
}: {
  title: string;
  n: number;
  of: number;
  none: string;
  note: string;
  more?: ReactNode;
}) {
  return (
    <li className="py-3 first:pt-1">
      <div className="flex items-baseline justify-between gap-3">
        <span className="text-foreground text-[14px] font-medium">{title}</span>
        {of > 0 && (
          <span className="text-muted-foreground font-mono text-[13px] whitespace-nowrap tabular-nums">
            <span className="text-foreground text-[17px]">{n}</span> of {of}
          </span>
        )}
      </div>
      {of > 0 && (
        <div aria-hidden="true" className="bg-muted mt-1.5 mb-1.5 h-1.5 rounded-full">
          <div className="bg-sage h-1.5 rounded-full" style={{ width: `${(n / of) * 100}%` }} />
        </div>
      )}
      <div className="text-muted-foreground flex flex-wrap justify-between gap-x-3 text-[13px]">
        <span className="min-w-0 break-words">{of > 0 ? note : none}</span>
        {of > 0 && more}
      </div>
    </li>
  );
}

function ValueCheck({ checkedAt }: { checkedAt: string | null }) {
  const [asked, setAsked] = useState(false);
  const check = useSecretHealth(asked);
  const report = check.data;
  if (report) {
    const weak = report.secrets.filter((s) => s.weak).length;
    const reused = report.secrets.filter((s) => s.reusedCount > 0).length;
    return (
      <li className="py-3" role="status">
        <p className="text-foreground text-[14px] font-medium">
          {weak + reused === 0 ? "No weak or reused values" : `${weak} weak, ${reused} reused`}
        </p>
        <div className="text-muted-foreground flex flex-wrap justify-between gap-x-3 text-[13px]">
          {report.checked} checked, nothing kept
          <CardLink href="/secret-health">Open Health</CardLink>
        </div>
      </li>
    );
  }
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 py-3">
      <div>
        <p className="text-foreground text-[14px] font-medium">Weak or reused values</p>
        <p className="text-muted-foreground text-[13px]">
          {check.isLoadingError
            ? "The check didn't finish."
            : checkedAt
              ? `You last checked ${relativeDays(checkedAt)}`
              : "You haven't checked yet"}
        </p>
      </div>
      <button
        type="button"
        className={`${buttonStyles.outline} ${compact}`}
        disabled={check.isFetching}
        onClick={() => (asked ? void check.refetch() : setAsked(true))}
      >
        {check.isFetching ? "Checking…" : "Check now"}
      </button>
    </li>
  );
}
