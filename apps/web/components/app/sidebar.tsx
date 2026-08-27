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
 * ruled off from the content. The header block carries the brand, the
 * workspace switcher, and the collapse control at the right edge —
 * expanded the toggle sits beside the switcher; collapsed the rail
 * stacks it under the mark. Collapsing persists, and the collapsed
 * state is read straight from localStorage through useSyncExternalStore
 * (server snapshot: expanded) — the toggle writes the store and pings
 * it with an event; cross-tab changes arrive via the storage event.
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

const toggleClasses =
  "text-env-cream-dim hover:bg-env-cream-faint hover:text-env-cream flex size-8 shrink-0 items-center justify-center rounded-sm transition-colors";

export function Sidebar() {
  const collapsed = useSyncExternalStore(subscribeToCollapsed, readCollapsed, readCollapsedServer);

  const toggle = () => {
    localStorage.setItem(COLLAPSED_KEY, readCollapsed() ? "0" : "1");
    window.dispatchEvent(new Event(COLLAPSED_EVENT));
  };

  return (
    <aside
      className={`bg-env-ink-2 border-env-line sticky top-0 hidden h-dvh shrink-0 flex-col border-r transition-[width] duration-200 ease-out lg:flex ${
        collapsed ? "w-[72px]" : "w-64"
      }`}
    >
      <div
        className={`border-env-line-soft flex h-16 shrink-0 border-b ${
          collapsed ? "flex-col justify-center gap-1 px-0" : "items-center gap-2 px-3"
        }`}
      >
        <Logo size={collapsed ? 22 : 26} showText={false} priority />
        {!collapsed && (
          <>
            <WorkspaceSwitcher />
            <button
              type="button"
              onClick={toggle}
              aria-label="Collapse sidebar"
              className={toggleClasses}
            >
              <PanelLeftClose size={15} strokeWidth={1.75} aria-hidden="true" />
            </button>
          </>
        )}
        {collapsed && (
          <button
            type="button"
            onClick={toggle}
            aria-label="Expand sidebar"
            className={toggleClasses}
          >
            <PanelLeftOpen size={15} strokeWidth={1.75} aria-hidden="true" />
          </button>
        )}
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
    </aside>
  );
}
