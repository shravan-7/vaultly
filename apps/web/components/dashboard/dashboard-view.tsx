"use client";

import Link from "next/link";
import { Search } from "lucide-react";
import { LoadError } from "@/components/app";
import { openCommandPalette } from "@/components/app/command-palette";
import { PageActions } from "@/components/app/page-actions";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { useSession } from "@/lib/auth";
import { useDashboardSummary } from "@/lib/dashboard/hooks";
import { greeting } from "@/lib/greeting";
import { useSecretsAtHand } from "@/lib/secrets/hooks";
import { can } from "@/lib/workspace/permissions";
import type { DashboardSummary, Workspace } from "@/types";
import { ActivityChart } from "./activity-chart";
import { AtHand } from "./at-hand";
import { FirstSteps } from "./first-steps";
import { MostOpened, VaultReach } from "./most-opened";
import { NeedsYou } from "./needs-you";
import { QuickActions } from "./quick-actions";
import { RecentActivity } from "./recent-activity";
import { SecurityPanel } from "./security-panel";
import { Upcoming } from "./upcoming";
import { WorthALook } from "./worth-a-look";
import { YourAccess } from "./your-access";
import { YourAccount } from "./your-account";

/**
 * DashboardView - where the day starts (ADR-093)
 *
 * Two pages, by what someone comes for. Whoever runs the workspace gets what
 * waits on them, how it's kept, and what happened. Everyone else gets their
 * secrets first, then their access and their account. Each card loads and
 * fails on its own, and shows only what its reader's role and vaults allow.
 */
export function DashboardView() {
  return (
    <div className="mx-auto max-w-[1360px]">
      <WorkspaceGate>{(workspace) => <Overview workspace={workspace} />}</WorkspaceGate>
    </div>
  );
}

function Overview({ workspace }: { workspace: Workspace }) {
  const { user } = useSession();
  const summary = useDashboardSummary();
  const counts = summary.data;
  const runs = can(workspace.role, "manage_members");

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-x-8 gap-y-4">
        <div className="min-w-0">
          <h1 className="text-2xl font-semibold tracking-[-0.02em]">
            {greeting(new Date(), user?.fullName)}
          </h1>
          {counts && <Counts counts={counts} />}
        </div>
        {can(workspace.role, "edit_secrets") && (
          <PageActions>
            <QuickActions />
          </PageActions>
        )}
      </div>
      {summary.isLoadingError && (
        <div className="mt-4">
          <LoadError what="the counts" onRetry={() => void summary.refetch()} />
        </div>
      )}
      {counts && runs && <FirstSteps workspace={workspace} counts={counts} />}
      <div className="mt-6">
        {runs ? (
          <ForWhoeverRunsIt workspace={workspace} />
        ) : (
          <ForEveryoneElse workspace={workspace} />
        )}
      </div>
    </>
  );
}

function ForWhoeverRunsIt({ workspace }: { workspace: Workspace }) {
  // Their own shortcuts take a column once there are some.
  const { data } = useSecretsAtHand();
  const atHand = data !== undefined && data.favorites.length + data.recent.length > 0;
  return (
    <div className="grid items-start gap-4 xl:grid-cols-6">
      <NeedsYou workspace={workspace} className="xl:col-span-4" />
      <SecurityPanel workspace={workspace} className="xl:col-span-2" />
      <ActivityChart className="xl:col-span-4" />
      <WorthALook className="xl:col-span-2" />
      <Upcoming everyone className="xl:col-span-6" />
      <VaultReach className={atHand ? "xl:col-span-2" : "xl:col-span-3"} />
      <MostOpened className={atHand ? "xl:col-span-2" : "xl:col-span-3"} />
      {atHand && (
        <div className="grid gap-4 sm:grid-cols-2 xl:col-span-2 xl:grid-cols-1">
          <AtHand mayCopy />
        </div>
      )}
      <RecentActivity className="xl:col-span-6" />
    </div>
  );
}

function ForEveryoneElse({ workspace }: { workspace: Workspace }) {
  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <button
        type="button"
        onClick={openCommandPalette}
        className="border-border bg-card text-muted-foreground hover:bg-muted flex h-13 items-center gap-3 rounded-xl border px-4 text-left text-[15px] transition-colors lg:col-span-2"
      >
        <Search size={17} strokeWidth={1.75} aria-hidden="true" />
        Find a secret or a vault
      </button>
      <AtHand mayCopy={can(workspace.role, "reveal_secrets")} />
      <YourAccess />
      <NeedsYou workspace={workspace} />
      <Upcoming className="lg:col-span-2" />
      <YourAccount className="lg:col-span-2" />
    </div>
  );
}

/** What there is, each number a link to the page that shows it. */
function Counts({ counts }: { counts: DashboardSummary }) {
  return (
    <ul
      aria-label="Counts"
      className="text-muted-foreground mt-2 flex flex-wrap gap-x-5 gap-y-1 text-[14px]"
    >
      <Count n={counts.secrets} one="secret" many="secrets" href="/vaults" />
      <Count n={counts.vaults} one="vault" many="vaults" href="/vaults" />
      <Count
        n={counts.expiringSoon}
        one="expiring soon"
        many="expiring soon"
        href="/vaults/expiring"
      />
      {counts.activeShareLinks !== null && (
        <Count
          n={counts.activeShareLinks}
          one="active share link"
          many="active share links"
          href="/share-links"
        />
      )}
    </ul>
  );
}

function Count({ n, one, many, href }: { n: number; one: string; many: string; href: string }) {
  return (
    <li>
      <Link href={href} className="hover:text-foreground underline-offset-4 hover:underline">
        <span className="text-foreground font-mono tabular-nums">{n}</span> {n === 1 ? one : many}
      </Link>
    </li>
  );
}
