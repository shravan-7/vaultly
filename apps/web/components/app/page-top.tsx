import { Link } from "@/components/link";
import { useParams, usePathname } from "@/lib/navigation";
import { ChevronRight } from "lucide-react";
import { useNavCounts } from "@/hooks/use-nav-counts";
import { useSecret } from "@/lib/secrets/hooks";
import { useVault } from "@/lib/vaults/hooks";
import { useCan } from "@/lib/workspace/permissions";
import { areaOf, isCurrentPath, showNavEntry, type NavArea } from "./nav-entries";
import { NavCount } from "./nav-row";
import { tabBar, tabStyle } from "./tabs";

/**
 * PageTop - where you are, over the page's title
 *
 * The way back up from a vault or a secret, or the pages of an area as tabs.
 * Other pages have their title and the sidebar, and nothing here.
 */
export function PageTop() {
  const area = areaOf(usePathname());
  return area ? <AreaTabs area={area} /> : <Crumbs />;
}

function AreaTabs({ area }: { area: NavArea }) {
  const pathname = usePathname();
  const allowed = useCan();
  const counts = useNavCounts();
  return (
    <nav aria-label={area.label} className={`${tabBar} mb-7 sm:mb-9`}>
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
              className={tabStyle(current)}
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
  if (pathname === "/secrets/new") {
    return <Trail steps={[{ label: "All secrets", href: "/secrets" }, { label: "New secret" }]} />;
  }
  if (!id || !UUID.test(id) || !pathname.startsWith(`/vaults/${id}`)) return null;
  return <VaultCrumbs id={id} />;
}

interface Step {
  label: string | undefined;
  href?: string;
  /** What gives way when the trail is too long: a secret's name; a vault's only past its share. */
  gives?: "first" | "then";
}

function VaultCrumbs({ id }: { id: string }) {
  const { data: vault } = useVault(id);
  const [, , , kind, secretId, action] = usePathname().split("/");
  const root = { label: "Vaults", href: "/vaults" };
  const inVault: Step = { label: vault?.name, href: `/vaults/${id}`, gives: "then" };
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
        { label: secret?.label, href: `/vaults/${vaultId}/secrets/${id}`, gives: "first" },
        ...(inside ? [{ label: inside }] : []),
      ]}
    />
  );
}

const GIVES = { first: "min-w-16", then: "max-w-[40%] shrink-0" };

/** The steps down to the page; the last is the page itself. One still loading holds its place. */
function Trail({ steps }: { steps: Step[] }) {
  return (
    <nav aria-label="Breadcrumb" className="mb-5 min-w-0 sm:mb-7">
      <ol className="flex min-w-0 items-center gap-2 text-base">
        {steps.map((step, i) => {
          const last = i === steps.length - 1;
          const text = step.label ?? (
            <span className="bg-muted block h-3 w-20 rounded-sm" aria-hidden="true" />
          );
          return (
            <li
              key={i}
              className={`flex items-center gap-2 ${step.gives ? GIVES[step.gives] : "shrink-0"}`}
            >
              {i > 0 && (
                <ChevronRight
                  size={17}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-faint shrink-0"
                />
              )}
              {last || !step.href ? (
                <span aria-current="page" className="text-foreground truncate">
                  {text}
                </span>
              ) : (
                <Link
                  href={step.href}
                  className="text-muted-foreground hover:text-foreground -my-2.5 truncate py-2.5 transition-colors"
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
