"use client";

import { useState } from "react";
import Link from "next/link";
import { CalendarClock } from "lucide-react";
import {
  EmptyState,
  LoadError,
  PageHeader,
  buttonStyles,
  tabBar,
  tabStyle,
  toast,
} from "@/components/app";
import { Loading } from "@/components/app/loading";
import { ShowMore } from "@/components/app/show-more";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { useUrlState } from "@/hooks/use-url-state";
import { count, formatDate, relativeDays } from "@/lib/format";
import { useExtendSecrets, useSecretsByExpiry } from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import { useCan } from "@/lib/workspace/permissions";
import type { SecretSearchResult } from "@/services/secrets";
import { ExtendDialog } from "./extend-dialog";
import { ExtendSecretDialog } from "./extend-secret-dialog";

const TABS = [
  { value: "7", within: 7, label: "Within 7 days", empty: "Nothing expires in the next 7 days" },
  { value: "30", within: 30, label: "30 days", empty: "Nothing expires in the next 30 days" },
  { value: "90", within: 90, label: "90 days", empty: "Nothing expires in the next 90 days" },
  { value: "expired", within: "expired", label: "Expired", empty: "Nothing has expired" },
] as const;

type Tab = (typeof TABS)[number];
const parseTab = (params: URLSearchParams): Tab =>
  // ?status=expired is how earlier emails and bookmarks have it.
  TABS.find((t) => t.value === (params.get("within") ?? params.get("status"))) ?? TABS[0];
const serializeTab = (tab: Tab) =>
  new URLSearchParams(tab.value === "7" ? {} : { within: tab.value });

/** Secrets that expire soon or already have, across the vaults you can open. */
export function ExpiringView() {
  const [tab, setTab] = useUrlState(parseTab, serializeTab);
  return (
    <div className="mx-auto max-w-6xl">
      <PageHeader
        title="Expiring secrets"
        description="From every vault you can open, the next to expire first. Change the value where it's used, then here."
      />
      <WorkspaceGate>
        {() => (
          <>
            <div role="group" aria-label="Which" className={`${tabBar} mt-6`}>
              {TABS.map((t) => (
                <button
                  key={t.value}
                  type="button"
                  aria-pressed={tab.value === t.value}
                  className={tabStyle(tab.value === t.value)}
                  onClick={() => setTab(t)}
                >
                  {t.label}
                </button>
              ))}
            </div>
            <ExpiringList key={tab.value} tab={tab} />
          </>
        )}
      </WorkspaceGate>
    </div>
  );
}

function ExpiringList({ tab }: { tab: Tab }) {
  const query = useSecretsByExpiry(tab.within);
  const edits = useCan()("edit_secrets");
  const extend = useExtendSecrets();
  const [ticked, setTicked] = useState<ReadonlySet<string>>(new Set());
  const [extending, setExtending] = useState<SecretSearchResult | "ticked" | null>(null);
  if (query.isPending) {
    return <Loading className="border-border bg-card mt-6 h-40 rounded-xl border" />;
  }
  if (query.isLoadingError) {
    return (
      <div className="mt-6">
        <LoadError what="the secrets" onRetry={() => void query.refetch()} />
      </div>
    );
  }
  const secrets = query.data.pages.flatMap((p) => p.results);
  const chosen = secrets.filter((s) => ticked.has(s.id));
  if (secrets.length === 0) {
    return (
      <div className="mt-6">
        <EmptyState
          icon={CalendarClock}
          title={tab.empty}
          description="Set an expiry on a secret to be reminded to change it."
        />
      </div>
    );
  }
  const tick = (id: string) => {
    const next = new Set(chosen.map((s) => s.id));
    if (!next.delete(id)) next.add(id);
    setTicked(next);
  };
  return (
    <div className="mt-6">
      {chosen.length > 0 && (
        <div
          role="group"
          aria-label="Selected secrets"
          className="border-border bg-background sticky top-16 z-20 mb-3 flex flex-wrap items-center gap-2 rounded-lg border px-4 py-2.5 lg:top-[72px]"
        >
          <p role="status" className="text-foreground mr-auto text-[14px]">
            {chosen.length} selected
          </p>
          <button
            type="button"
            className={buttonStyles.primary}
            onClick={() => setExtending("ticked")}
          >
            <CalendarClock size={14} strokeWidth={1.75} aria-hidden="true" />
            Extend
          </button>
          <button type="button" className={buttonStyles.ghost} onClick={() => setTicked(new Set())}>
            Clear
          </button>
        </div>
      )}
      <ul
        aria-label="Expiring secrets"
        className="border-border bg-card divide-border-subtle divide-y rounded-xl border"
      >
        {secrets.map((s) => (
          <li key={s.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 sm:px-5">
            {edits && (
              <input
                type="checkbox"
                aria-label={`Select ${s.label}`}
                checked={ticked.has(s.id)}
                onChange={() => tick(s.id)}
              />
            )}
            <div className="min-w-0 flex-1 basis-48">
              <Link
                href={`/vaults/${s.vaultId}/secrets/${s.id}`}
                className="text-foreground block truncate text-[14px] font-medium"
              >
                {s.label}
              </Link>
              <p className="text-muted-foreground mt-0.5 truncate text-[13px]">
                {secretTypeSpec(s.type).label} in {s.vaultName}
              </p>
            </div>
            {s.expiresAt && (
              <time
                dateTime={s.expiresAt}
                title={formatDate(s.expiresAt)}
                className="text-warning text-[13px] tabular-nums"
              >
                {tab.within === "expired" ? "expired" : "expires"} {relativeDays(s.expiresAt)}
              </time>
            )}
            {edits && (
              <div className="flex gap-2">
                <Link
                  href={`/vaults/${s.vaultId}/secrets/${s.id}/edit`}
                  aria-label={`Change ${s.label}`}
                  className={buttonStyles.outline}
                >
                  Change it
                </Link>
                <button
                  type="button"
                  aria-label={`Extend ${s.label}`}
                  className={buttonStyles.ghost}
                  onClick={() => setExtending(s)}
                >
                  Extend
                </button>
              </div>
            )}
          </li>
        ))}
      </ul>
      <ShowMore query={query} />
      {extending === "ticked" && (
        <ExtendDialog
          n={chosen.length}
          onClose={() => setExtending(null)}
          onSave={async (days) => {
            await extend.mutateAsync({ secrets: chosen, days });
            toast.success(`Expiry updated on ${count(chosen.length, "secret")}`);
            setTicked(new Set());
          }}
        />
      )}
      {extending && extending !== "ticked" && (
        <ExtendSecretDialog
          secret={extending}
          open
          onOpenChange={(open) => !open && setExtending(null)}
        />
      )}
    </div>
  );
}
