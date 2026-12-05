"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Menu } from "@base-ui/react/menu";
import { Check, ChevronsUpDown, LayoutList, Plus } from "lucide-react";
import { useSession } from "@/lib/auth";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { useWorkspaceStore } from "@/lib/workspace/store";

/**
 * WorkspaceSwitcher - which vault door you're standing at
 *
 * The sidebar's identity block: the current workspace membership (the
 * explicit choice if it still resolves, otherwise the first membership)
 * with the others a menu away. The choice persists and drives the
 * X-Workspace-ID header on every workspace-scoped request.
 *
 * Until memberships resolve it is a skeleton bar; with no workspace yet
 * it is a link to create one; if the list can't load it falls back to a
 * quiet placeholder in the trigger's shape — no fabricated workspace
 * names, and no brand wordmark (the sidebar already names the app).
 */
export function WorkspaceSwitcher() {
  const { isAuthenticated } = useSession();
  const router = useRouter();
  const setWorkspace = useWorkspaceStore((state) => state.setWorkspace);
  const { workspaces: memberships, current, isPending, isError } = useCurrentWorkspace();

  if (!isAuthenticated || isPending) {
    return (
      <div className="min-w-0 flex-1" aria-hidden="true">
        <span className="bg-env-cream-faint block h-3 w-24 animate-pulse rounded-sm" />
      </div>
    );
  }

  // No workspace yet: the seat becomes the way to make one.
  if (!isError && !current) {
    return (
      <Link
        href="/workspaces?new=1"
        className="env-no-theme text-env-cream-mid hover:text-env-cream hover:bg-env-cream-faint flex min-w-0 flex-1 items-center gap-1.5 rounded-sm py-1.5 pr-1 transition-colors"
      >
        <Plus size={14} strokeWidth={1.75} aria-hidden="true" className="shrink-0" />
        <span className="min-w-0 flex-1 truncate text-[14px] leading-tight font-medium">
          Create workspace
        </span>
      </Link>
    );
  }

  // The list couldn't load. Render the switcher's shape as a quiet
  // placeholder so the bar reads correctly - generic label, no menu, no
  // fabricated names.
  if (isError || !current) {
    return (
      <span
        aria-disabled="true"
        title="Workspaces couldn't load"
        className="text-env-cream-dim flex min-w-0 flex-1 cursor-default items-center gap-1.5 py-1.5 pr-1 opacity-70"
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
      <Menu.Trigger className="group hover:bg-env-cream-faint flex min-w-0 flex-1 items-center gap-1.5 rounded-sm py-1.5 pr-1 text-left transition-colors">
        <span className="text-env-cream min-w-0 flex-1 truncate text-[15px] leading-tight font-semibold tracking-[-0.01em]">
          {current.name}
        </span>
        <ChevronsUpDown
          size={14}
          strokeWidth={1.75}
          aria-hidden="true"
          className="text-env-cream-dim shrink-0"
        />
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner align="start" side="bottom" sideOffset={6} className="z-50">
          <Menu.Popup className="bg-env-ink-2 border-env-line env-shadow-paper-soft w-64 rounded-sm border p-1.5">
            <Menu.Group>
              <Menu.GroupLabel className="env-label px-3 pt-2 pb-2">Workspaces</Menu.GroupLabel>
              {memberships.map((workspace) => {
                const active = workspace.id === current.id;
                return (
                  <Menu.Item
                    key={workspace.id}
                    onClick={() => setWorkspace(workspace.id)}
                    className={`flex h-11 cursor-pointer items-center gap-3 rounded-sm px-3 transition-colors outline-none ${
                      active
                        ? "bg-env-cream-faint"
                        : "hover:bg-env-cream-faint data-[highlighted]:bg-env-cream-faint"
                    }`}
                  >
                    <span className="flex w-4 shrink-0 justify-center">
                      {active && (
                        <Check
                          size={15}
                          strokeWidth={1.75}
                          aria-hidden="true"
                          className="text-env-cream"
                        />
                      )}
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="text-env-cream block truncate text-[13px] leading-tight font-medium">
                        {workspace.name}
                      </span>
                      <span className="env-num text-env-cream-dim mt-0.5 block truncate text-[10px] leading-tight">
                        {workspace.type} · {workspace.role}
                      </span>
                    </span>
                  </Menu.Item>
                );
              })}
            </Menu.Group>
            <Menu.Separator className="bg-env-line mx-1 my-1.5 h-px" />
            <Menu.Item
              onClick={() => router.push("/workspaces")}
              className="text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream data-[highlighted]:bg-env-cream-faint data-[highlighted]:text-env-cream flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-[13px] font-medium transition-colors outline-none"
            >
              <LayoutList
                size={15}
                strokeWidth={1.75}
                aria-hidden="true"
                className="text-env-cream-dim"
              />
              All workspaces
            </Menu.Item>
            <Menu.Item
              onClick={() => router.push("/workspaces?new=1")}
              className="text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream data-[highlighted]:bg-env-cream-faint data-[highlighted]:text-env-cream flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-[13px] font-medium transition-colors outline-none"
            >
              <Plus
                size={15}
                strokeWidth={1.75}
                aria-hidden="true"
                className="text-env-cream-dim"
              />
              New workspace
            </Menu.Item>
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  );
}
