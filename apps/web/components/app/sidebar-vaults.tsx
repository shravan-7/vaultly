"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { FolderLock, Plus } from "lucide-react";
import { useSidebarVaults } from "@/lib/vaults/hooks";
import { useCan } from "@/lib/workspace/permissions";
import { isCurrentPath } from "./nav-entries";
import { rowIcon, rowTone } from "./nav-row";

/**
 * SidebarVaults - the vaults themselves, a click away from any page
 *
 * The pinned ones and those used last, as many as fit without a scroll of
 * their own; the heading opens the list of all of them.
 */
export function SidebarVaults({ onNavigate }: { onNavigate?: (() => void) | undefined }) {
  const pathname = usePathname();
  const allowed = useCan();
  const { data } = useSidebarVaults();
  const vaults = data?.vaults ?? [];
  const more = (data?.total ?? 0) > vaults.length;
  const open = vaults.find((v) => isCurrentPath(pathname, `/vaults/${v.id}`));
  // A vault that isn't in the short list is still somewhere under Vaults.
  const onList = !open && isCurrentPath(pathname, "/vaults");
  const go = onNavigate ? { onClick: onNavigate } : {};

  return (
    <div className="flex flex-col gap-0.5">
      <div className="flex items-center gap-1">
        <Link
          href="/vaults"
          {...go}
          aria-current={onList ? "page" : undefined}
          className={`flex h-11 flex-1 items-center rounded-lg px-3 text-sm font-medium transition-colors lg:h-9 ${
            onList ? rowTone(true) : "text-muted-foreground hover:bg-muted hover:text-foreground"
          }`}
        >
          Vaults
        </Link>
        {allowed("manage_vaults") && (
          <Link
            href="/vaults?new=1"
            {...go}
            aria-label="New vault"
            className="text-muted-foreground hover:bg-muted hover:text-foreground flex size-11 items-center justify-center rounded-lg transition-colors lg:size-9"
          >
            <Plus size={18} strokeWidth={1.75} aria-hidden="true" />
          </Link>
        )}
      </div>
      {vaults.length > 0 && (
        <ul aria-label="Your vaults" className="flex flex-col gap-0.5">
          {vaults.map((vault) => {
            const current = vault === open;
            return (
              <li key={vault.id}>
                <Link
                  href={`/vaults/${vault.id}`}
                  {...go}
                  aria-current={current ? "page" : undefined}
                  className={`flex h-11 items-center gap-3 rounded-lg px-3 text-base transition-colors lg:h-10 ${
                    current ? "font-semibold" : "font-medium"
                  } ${rowTone(current)}`}
                >
                  <FolderLock
                    size={19}
                    strokeWidth={1.75}
                    aria-hidden="true"
                    className={`shrink-0 ${rowIcon(current)}`}
                  />
                  <span className="min-w-0 flex-1 truncate">{vault.name}</span>
                  {vault.secretCount !== undefined && (
                    <span className="text-muted-foreground text-sm font-medium tabular-nums">
                      {vault.secretCount}
                      <span className="sr-only">
                        {vault.secretCount === 1 ? " secret" : " secrets"}
                      </span>
                    </span>
                  )}
                </Link>
              </li>
            );
          })}
        </ul>
      )}
      {more && (
        <Link
          href="/vaults"
          {...go}
          className="text-muted-foreground hover:bg-muted hover:text-foreground flex h-11 items-center rounded-lg px-3 text-sm font-medium transition-colors lg:h-10"
        >
          All vaults
        </Link>
      )}
    </div>
  );
}
