"use client";

import { useQuery } from "@tanstack/react-query";
import { Menu } from "@base-ui/react/menu";
import { Check, ChevronsUpDown } from "lucide-react";
import { useSession } from "@/lib/auth";
import { WORKSPACES_QUERY_KEY } from "@/lib/workspace/resolve";
import { useWorkspaceStore } from "@/lib/workspace/store";
import { workspaceService } from "@/services/workspaces";

/**
 * WorkspaceSwitcher - which vault door you're standing at
 *
 * The sidebar's identity block: the current workspace membership (the
 * explicit choice if it still resolves, otherwise the first membership)
 * with the others a menu away. The choice persists and drives the
 * X-Workspace-ID header on every workspace-scoped request.
 *
 * Until memberships resolve it is a skeleton bar; if the API is
 * unreachable it falls back to the plain wordmark — no fabricated
 * workspace names.
 */
export function WorkspaceSwitcher() {
  const { isAuthenticated } = useSession();
  const chosenId = useWorkspaceStore((state) => state.workspaceId);
  const setWorkspace = useWorkspaceStore((state) => state.setWorkspace);

  const { data, isPending, isError } = useQuery({
    queryKey: WORKSPACES_QUERY_KEY,
    queryFn: () => workspaceService.list(),
    enabled: isAuthenticated,
  });

  const memberships = data?.data ?? [];
  const current = memberships.find((workspace) => workspace.id === chosenId) ?? memberships[0];

  if (!isAuthenticated || isPending) {
    return (
      <div className="min-w-0 flex-1" aria-hidden="true">
        <span className="bg-env-cream-faint block h-3 w-24 animate-pulse rounded-sm" />
      </div>
    );
  }

  // Offline or no memberships: keep the brand wordmark, offer no menu.
  if (isError || !current) {
    return (
      <span className="text-env-cream min-w-0 flex-1 truncate text-[15px] font-semibold tracking-[-0.01em]">
        Vaultly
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
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  );
}
