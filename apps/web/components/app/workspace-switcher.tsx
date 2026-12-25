"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Menu } from "@base-ui/react/menu";
import { Check, ChevronsUpDown, LayoutList, Plus } from "lucide-react";
import { useSession } from "@/lib/auth";
import { confirmLeave } from "@/lib/leave-guard";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { useWorkspaceStore } from "@/lib/workspace/store";

/**
 * WorkspaceSwitcher - which vault door you're standing at
 *
 * The top of the sidebar: the current workspace membership (the
 * explicit choice if it still resolves, otherwise the first membership)
 * with the others a menu away. The choice persists and drives the
 * X-Workspace-ID header on every workspace-scoped request.
 *
 * Until memberships resolve it is a skeleton bar; with no workspace yet
 * it is a link to create one; if the list can't load it falls back to a
 * quiet placeholder in the trigger's shape — no fabricated workspace
 * names.
 */
export function WorkspaceSwitcher({ compact = false }: { compact?: boolean }) {
  const { isAuthenticated } = useSession();
  const router = useRouter();
  const setWorkspace = useWorkspaceStore((state) => state.setWorkspace);
  const { workspaces: memberships, current, isPending, isLoadingError } = useCurrentWorkspace();

  if (!isAuthenticated || isPending) {
    return (
      <div className="min-w-0 flex-1" aria-hidden="true">
        <span className="bg-muted block h-3 w-24 animate-pulse rounded-sm" />
      </div>
    );
  }

  // No workspace yet: the seat becomes the way to make one.
  if (!isLoadingError && !current) {
    return (
      <Link
        href="/workspaces?new=1"
        aria-label={compact ? "Create workspace" : undefined}
        className="text-muted-foreground hover:text-foreground hover:bg-muted flex h-11 min-w-0 flex-1 items-center gap-1.5 rounded-lg px-2 transition-colors"
      >
        <Plus size={14} strokeWidth={1.75} aria-hidden="true" className="shrink-0" />
        {!compact && (
          <span className="min-w-0 flex-1 truncate text-[14px] leading-tight font-medium">
            Create workspace
          </span>
        )}
      </Link>
    );
  }

  // The list couldn't load. Render the switcher's shape as a quiet
  // placeholder so the bar reads correctly - generic label, no menu, no
  // fabricated names.
  if (isLoadingError || !current) {
    return (
      <span
        aria-disabled="true"
        title="Workspaces couldn't load"
        className="text-faint flex min-w-0 flex-1 cursor-default items-center gap-1.5 py-1.5 pr-1 opacity-70"
      >
        <span className="min-w-0 flex-1 truncate text-[15px] leading-tight font-semibold tracking-[-0.01em]">
          Workspace
        </span>
        <ChevronsUpDown
          size={14}
          strokeWidth={1.75}
          aria-hidden="true"
          className="shrink-0 opacity-70"
        />
      </span>
    );
  }

  return (
    <Menu.Root>
      <Menu.Trigger
        aria-label={compact ? current.name : undefined}
        className={`hover:bg-muted flex h-11 min-w-0 items-center gap-2.5 rounded-lg text-left transition-colors ${
          compact ? "w-11 justify-center" : "flex-1 px-2"
        }`}
      >
        <span
          aria-hidden="true"
          className="bg-sage-fill text-sage-ink flex size-[26px] shrink-0 items-center justify-center rounded-[7px] text-[12px] font-semibold uppercase"
        >
          {[...current.name.trim()][0]}
        </span>
        {!compact && (
          <>
            <span className="text-foreground min-w-0 truncate text-[14.5px] leading-tight font-semibold">
              {current.name}
            </span>
            <ChevronsUpDown
              size={14}
              strokeWidth={1.75}
              aria-hidden="true"
              className="text-faint shrink-0"
            />
          </>
        )}
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner align="start" side="bottom" sideOffset={6} className="z-50">
          <Menu.Popup className="bg-card border-border shadow-card w-64 rounded-lg border p-1.5">
            <Menu.Group>
              <Menu.GroupLabel className="microcap px-3 pt-2 pb-2">Workspaces</Menu.GroupLabel>
              {memberships.map((workspace) => {
                const active = workspace.id === current.id;
                return (
                  <Menu.Item
                    key={workspace.id}
                    onClick={() => confirmLeave(() => setWorkspace(workspace.id))}
                    className={`flex h-11 cursor-pointer items-center gap-3 rounded-sm px-3 transition-colors outline-none ${
                      active ? "bg-muted" : "hover:bg-muted data-[highlighted]:bg-muted"
                    }`}
                  >
                    <span className="flex w-4 shrink-0 justify-center">
                      {active && (
                        <Check
                          size={15}
                          strokeWidth={1.75}
                          aria-hidden="true"
                          className="text-foreground"
                        />
                      )}
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="text-foreground block truncate text-[13px] leading-tight font-medium">
                        {workspace.name}
                      </span>
                      <span className="text-faint mt-0.5 block truncate font-mono text-[13px] leading-tight tabular-nums">
                        {workspace.type} · {workspace.role}
                      </span>
                    </span>
                  </Menu.Item>
                );
              })}
            </Menu.Group>
            <Menu.Separator className="bg-border mx-1 my-1.5 h-px" />
            <Menu.Item
              onClick={() => confirmLeave(() => router.push("/workspaces"))}
              className="text-muted-foreground hover:bg-muted hover:text-foreground data-[highlighted]:bg-muted data-[highlighted]:text-foreground flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-[13px] font-medium transition-colors outline-none"
            >
              <LayoutList size={15} strokeWidth={1.75} aria-hidden="true" className="text-faint" />
              All workspaces
            </Menu.Item>
            <Menu.Item
              onClick={() => confirmLeave(() => router.push("/workspaces?new=1"))}
              className="text-muted-foreground hover:bg-muted hover:text-foreground data-[highlighted]:bg-muted data-[highlighted]:text-foreground flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-[13px] font-medium transition-colors outline-none"
            >
              <Plus size={15} strokeWidth={1.75} aria-hidden="true" className="text-faint" />
              New workspace
            </Menu.Item>
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  );
}
