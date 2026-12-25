"use client";

import Link from "next/link";
import { useParams, usePathname } from "next/navigation";
import { ChevronRight } from "lucide-react";
import { useNavCounts } from "@/hooks/use-nav-counts";
import { useSecret } from "@/lib/secrets/hooks";
import { useVault } from "@/lib/vaults/hooks";
import { useCan } from "@/lib/workspace/permissions";
import { NAV_ENTRIES, areaOf, isCurrentPath, showNavEntry, type NavArea } from "./nav-entries";
import { NavCount } from "./nav-row";
import { setActionsSlot } from "./page-actions";
import { tabBar, tabStyle } from "./tabs";

/**
 * PageBar - the top of the page, on a wide screen
 *
 * Where you are on the left: the way back up, or the pages of an area as
 * tabs. The page's own buttons are on the right (PageActions). It stays while
 * the page scrolls.
 */
export function PageBar() {
  const pathname = usePathname();
  const area = areaOf(pathname);
  return (
    <div className="bg-panel sticky top-0 z-30 hidden pt-2 lg:block">
      <div className="bg-background border-border flex min-h-14 items-center justify-between gap-6 rounded-t-[14px] border px-6">
        {area ? <AreaTabs area={area} /> : <Crumbs />}
        <div ref={setActionsSlot} className="flex shrink-0 items-center gap-2 py-2" />
      </div>
    </div>
  );
}

/** The same tabs on a small screen, under the bar with the menu. */
export function PhoneAreaTabs() {
  const area = areaOf(usePathname());
  if (!area) return null;
  return (
    <div className="border-border border-b px-4 lg:hidden">
      <AreaTabs area={area} />
    </div>
  );
}

function AreaTabs({ area }: { area: NavArea }) {
  const pathname = usePathname();
  const allowed = useCan();
  const counts = useNavCounts();
  return (
    <nav
      aria-label={area.label}
      className={`${tabBar} border-b-0 lg:-mb-px lg:h-14 lg:self-end lg:overflow-visible`}
    >
      {area.entries
        .filter((e) => showNavEntry(e, allowed, false))
        .map(({ href, label }) => {
          const current = isCurrentPath(pathname, href);
          const count = counts[href] ?? 0;
          return (
            <Link
              key={href}
              href={href}
              aria-current={current ? "page" : undefined}
              className={`${tabStyle(current)} h-11 lg:h-14`}
            >
              {label}
              {count > 0 && (
                <NavCount
                  count={count}
                  what={href === "/access-requests" ? "pending" : "expiring"}
                />
              )}
            </Link>
          );
        })}
    </nav>
  );
}

const UUID = /^[0-9a-f-]{36}$/;

/** Pages that aren't in the sidebar. */
const OTHER_PAGES: Record<string, string> = {
  "/workspaces": "Workspaces",
  "/device": "Sign in the CLI",
};

/** What a page inside a vault is for, when it isn't the vault or a secret. */
const INSIDE: Record<string, string> = {
  new: "New secret",
  edit: "Edit",
  import: "Import",
  exports: "Export",
};

function Crumbs() {
  const pathname = usePathname();
  const { id } = useParams<{ id?: string }>();
  if (id && UUID.test(id) && pathname.startsWith(`/vaults/${id}`)) return <VaultCrumbs id={id} />;
  const label =
    NAV_ENTRIES.find((e) => isCurrentPath(pathname, e.href))?.label ?? OTHER_PAGES[pathname];
  return <Trail steps={label ? [{ label }] : []} />;
}

interface Step {
  label: string | undefined;
  href?: string;
  color?: string | undefined;
}

function VaultCrumbs({ id }: { id: string }) {
  const { data: vault } = useVault(id);
  const [, , , kind, secretId, action] = usePathname().split("/");
  const root = { label: "Vaults", href: "/vaults" };
  const inVault = { label: vault?.name, color: vault?.color, href: `/vaults/${id}` };
  if (kind === "secrets" && secretId && UUID.test(secretId)) {
    return <SecretCrumbs vaultId={id} id={secretId} before={[root, inVault]} action={action} />;
  }
  const inside = INSIDE[secretId ?? ""] ?? INSIDE[kind ?? ""];
  return <Trail steps={[root, inVault, ...(inside ? [{ label: inside }] : [])]} />;
}

function SecretCrumbs({
  vaultId,
  id,
  before,
  action,
}: {
  vaultId: string;
  id: string;
  before: Step[];
  action: string | undefined;
}) {
  const { data: secret } = useSecret(vaultId, id);
  const inside = INSIDE[action ?? ""];
  return (
    <Trail
      steps={[
        ...before,
        { label: secret?.label, href: `/vaults/${vaultId}/secrets/${id}` },
        ...(inside ? [{ label: inside }] : []),
      ]}
    />
  );
}

/** The steps down to the page; the last is the page itself. One still loading holds its place. */
function Trail({ steps }: { steps: Step[] }) {
  return (
    <nav aria-label="Breadcrumb" className="min-w-0">
      <ol className="flex min-w-0 items-center gap-1.5 text-[13.5px]">
        {steps.map((step, i) => {
          const last = i === steps.length - 1;
          const text = step.label ?? (
            <span className="bg-muted block h-3 w-20 rounded-sm" aria-hidden="true" />
          );
          return (
            <li key={i} className="flex min-w-0 items-center gap-1.5">
              {i > 0 && (
                <ChevronRight
                  size={14}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-faint shrink-0"
                />
              )}
              {step.color && (
                <span
                  aria-hidden="true"
                  className="size-2.5 shrink-0 rounded-[3px]"
                  style={{ backgroundColor: step.color }}
                />
              )}
              {last || !step.href ? (
                <span aria-current="page" className="text-foreground truncate font-medium">
                  {text}
                </span>
              ) : (
                <Link
                  href={step.href}
                  className="text-muted-foreground hover:text-foreground truncate transition-colors"
                >
                  {text}
                </Link>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
