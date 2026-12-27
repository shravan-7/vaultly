import { useEffect, useState } from "react";
import { Link } from "@/components/link";
import { Search } from "lucide-react";
import { LoadError } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { openCommandPalette } from "@/components/app/command-palette";
import { modKey } from "@/lib/mod-key";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { useSession } from "@/lib/auth";
import { useAccessRequests } from "@/lib/access/hooks";
import { useDashboardAttention, useDashboardSummary } from "@/lib/dashboard/hooks";
import { greeting } from "@/lib/greeting";
import { useSecretsAtHand } from "@/lib/secrets/hooks";
import { useActiveShareLinks } from "@/lib/shares/hooks";
import { useAllVaults } from "@/lib/vaults/hooks";
import { useInvites, useMembers } from "@/lib/workspace/hooks";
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
 * The search and the secrets at hand first: most come for one. Then two pages,
 * by who it is. Whoever runs the workspace gets what waits on them, how it's
 * kept, and what happened; everyone else gets what waits on them, their access
 * and their account. The first screen comes in at once, so nothing on it moves
 * under a finger; each part fails on its own, and shows only what its reader's
 * role and vaults allow.
 */
export function DashboardView() {
  return <WorkspaceGate>{(workspace) => <Overview workspace={workspace} />}</WorkspaceGate>;
}

/** Longer than this, and what has come in is worth more than a still page. */
const WAIT_MS = 1_500;

/** Whether the first screen's parts have settled. The parts ask under the same keys: each is one request. */
function useFirstScreen(workspace: Workspace): boolean {
  const runs = can(workspace.role, "manage_members");
  const [waited, setWaited] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setWaited(true), WAIT_MS);
    return () => clearTimeout(timer);
  }, []);
  const parts = [
    useDashboardSummary(),
    useSecretsAtHand(),
    useDashboardAttention(),
    useActiveShareLinks(can(workspace.role, "share_secrets")),
    useAccessRequests({ status: "pending" }, can(workspace.role, "manage_vault_access")),
    useAccessRequests({ mine: true, status: "pending" }, !runs),
    useAllVaults(!runs),
    // What "First steps" and the count of second factors go by.
    useMembers(runs ? workspace.id : null),
    useInvites(workspace.id, runs),
  ];
  return waited || parts.every((part) => !part.isLoading);
}

function Overview({ workspace }: { workspace: Workspace }) {
  const { user } = useSession();
  const summary = useDashboardSummary();
  const counts = summary.data;
  const runs = can(workspace.role, "manage_members");

  const ready = useFirstScreen(workspace);

  return (
    <>
      {!ready && (
        <div className="space-y-6">
          <h1>{greeting(new Date(), user?.fullName)}</h1>
          <Loading className="bg-muted h-[70vh] rounded-xl" />
        </div>
      )}
      {/* There from the start, so every part asks at once. */}
      <div hidden={!ready} className="space-y-12 sm:space-y-14">
        <div className="space-y-6">
          <div className="flex flex-wrap items-end justify-between gap-x-8 gap-y-4">
            <div className="min-w-0">
              <h1>{greeting(new Date(), user?.fullName)}</h1>
              {counts && <Counts counts={counts} />}
            </div>
            {can(workspace.role, "edit_secrets") && <QuickActions />}
          </div>
          {summary.isLoadingError && (
            <LoadError what="the counts" onRetry={() => void summary.refetch()} />
          )}
          <SearchField />
          <AtHand mayCopy={can(workspace.role, "reveal_secrets")} />
        </div>
        {counts && runs && <FirstSteps workspace={workspace} counts={counts} />}
        {runs ? (
          <ForWhoeverRunsIt workspace={workspace} counts={counts} />
        ) : (
          <ForEveryoneElse workspace={workspace} />
        )}
      </div>
    </>
  );
}

/** Looks like a field, and opens the search, where you type. */
function SearchField() {
  return (
    <button
      type="button"
      onClick={openCommandPalette}
      className="border-field bg-card text-muted-foreground hover:border-faint flex h-14 w-full items-center gap-3.5 rounded-xl border-[1.5px] px-4 text-left text-lg font-medium transition-colors sm:h-16 sm:px-5"
    >
      <Search size={22} strokeWidth={1.75} aria-hidden="true" className="shrink-0" />
      <span className="min-w-0 flex-1 truncate">Find a secret or a vault</span>
      <kbd
        aria-hidden="true"
        suppressHydrationWarning
        className="border-border hidden rounded-md border px-2 py-0.5 font-sans text-sm font-medium sm:block"
      >
        {modKey()} K
      </kbd>
    </button>
  );
}

const pair = "grid gap-x-14 gap-y-12 sm:gap-y-14 xl:grid-cols-[minmax(0,1.75fr)_minmax(0,1fr)]";

function ForWhoeverRunsIt({
  workspace,
  counts,
}: {
  workspace: Workspace;
  counts: DashboardSummary | undefined;
}) {
  // Before the first secret the rest would only say "nothing", six times over.
  const empty = counts?.secrets === 0;
  return (
    <>
      <div className={pair}>
        <NeedsYou workspace={workspace} />
        <SecurityPanel workspace={workspace} />
      </div>
      {!empty && <Upcoming everyone />}
      {counts?.vaults !== 0 && <VaultReach mayAdd={can(workspace.role, "manage_vaults")} />}
      {!empty && (
        <>
          <div className={pair}>
            <ActivityChart />
            <WorthALook />
          </div>
          <div className={pair}>
            <RecentActivity />
            <MostOpened />
          </div>
        </>
      )}
    </>
  );
}

function ForEveryoneElse({ workspace }: { workspace: Workspace }) {
  return (
    <>
      <div className="grid gap-x-14 gap-y-12 sm:gap-y-14 lg:grid-cols-2">
        <NeedsYou workspace={workspace} />
        <YourAccess />
      </div>
      <Upcoming />
      <YourAccount />
    </>
  );
}

/** What there is, each number a link to the page that shows it. */
function Counts({ counts }: { counts: DashboardSummary }) {
  return (
    <ul
      aria-label="Counts"
      className="text-muted-foreground mt-2 flex flex-wrap gap-x-5 gap-y-1 text-base"
    >
      <Count n={counts.secrets} one="secret" many="secrets" href="/secrets" />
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
        <span className="text-foreground tabular-nums">{n}</span> {n === 1 ? one : many}
      </Link>
    </li>
  );
}
