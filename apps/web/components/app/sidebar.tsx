"use client";

import { useSyncExternalStore } from "react";
import { PanelLeftClose, PanelLeftOpen } from "lucide-react";
import { Logo } from "@/components/logo";
import { CommandPaletteTrigger } from "./command-palette";
import { SidebarNav } from "./sidebar-nav";
import { UserMenu } from "./user-menu";
import { WorkspaceSwitcher } from "./workspace-switcher";

/**
 * Sidebar - the app's fixed registry
 *
 * A quiet second surface (one step lighter than the working ground)
 * ruled off from the content. The header block carries the brand and
 * the workspace switcher; the collapse control floats on the rail's
 * right seam, straddling the border. Being out of flow, it rides the
 * edge through the width transition — it cannot wrap or squeeze the
 * header mid-animation. Collapsing persists; the state is read from
 * localStorage through useSyncExternalStore (server snapshot:
 * expanded), the toggle writes the store and pings it with an event,
 * and cross-tab changes arrive via the storage event.
 */

const COLLAPSED_KEY = "vaultly.sidebar-collapsed";
const COLLAPSED_EVENT = "vaultly:sidebar-collapsed";

function subscribeToCollapsed(callback: () => void) {
  window.addEventListener(COLLAPSED_EVENT, callback);
  window.addEventListener("storage", callback);
  return () => {
    window.removeEventListener(COLLAPSED_EVENT, callback);
    window.removeEventListener("storage", callback);
  };
}

const readCollapsed = () => localStorage.getItem(COLLAPSED_KEY) === "1";
const readCollapsedServer = () => false;

export function Sidebar() {
  const collapsed = useSyncExternalStore(subscribeToCollapsed, readCollapsed, readCollapsedServer);

  const toggle = () => {
    localStorage.setItem(COLLAPSED_KEY, readCollapsed() ? "0" : "1");
    window.dispatchEvent(new Event(COLLAPSED_EVENT));
  };

  return (
    <aside
      className={`bg-env-ink-2 border-env-line sticky top-0 hidden h-dvh shrink-0 border-r transition-[width] duration-200 ease-out lg:flex ${
        collapsed ? "w-[72px]" : "w-64"
      }`}
    >
      {/* The collapse control, pinned to the seam — out of the header's
          flow so the width transition can never wrap or squeeze it. */}
      <button
        type="button"
        onClick={toggle}
        aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
        className="bg-env-ink-2 border-env-line text-env-cream-dim hover:bg-env-cream-faint hover:text-env-cream absolute top-4 -right-4 z-20 flex size-8 items-center justify-center rounded-sm border transition-colors"
      >
        {collapsed ? (
          <PanelLeftOpen size={15} strokeWidth={1.75} aria-hidden="true" />
        ) : (
          <PanelLeftClose size={15} strokeWidth={1.75} aria-hidden="true" />
        )}
      </button>

      <div className="flex min-w-0 flex-1 flex-col">
        <div
          className={`border-env-line-soft flex h-16 shrink-0 items-center border-b ${
            collapsed ? "justify-center px-0" : "gap-2 px-3"
          }`}
        >
          <Logo size={26} showText={false} priority />
          {!collapsed && <WorkspaceSwitcher />}
        </div>

        <div className="flex-1 overflow-y-auto p-3">
          <div className={collapsed ? "mb-3" : "mb-4"}>
            <CommandPaletteTrigger collapsed={collapsed} />
          </div>
          <SidebarNav collapsed={collapsed} />
        </div>

        <div className="border-env-line-soft shrink-0 border-t p-3">
          <UserMenu compact={collapsed} />
        </div>
      </div>
    </aside>
  );
}
