"use client";

import { useSyncExternalStore } from "react";
import { PanelLeftClose, PanelLeftOpen } from "lucide-react";
import { Logo } from "@/components/logo";
import { CommandPaletteTrigger } from "./command-palette";
import { SidebarNav } from "./sidebar-nav";
import { UserMenu } from "./user-menu";

/**
 * Sidebar - the app's fixed registry
 *
 * A quiet second surface (one step lighter than the working ground)
 * ruled off from the content: identity up top, the five destinations,
 * and the session pinned to the bottom edge. Collapses to an icon rail
 * when the working surface wants the width; the choice persists.
 *
 * The collapsed state is read straight from localStorage through
 * useSyncExternalStore (server snapshot: expanded), and the toggle
 * writes the store and pings it with an event — no effect-set state,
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
      className={`bg-env-ink-2 border-env-line sticky top-0 hidden h-dvh shrink-0 flex-col border-r transition-[width] duration-200 ease-out lg:flex ${
        collapsed ? "w-[72px]" : "w-64"
      }`}
    >
      <div
        className={`border-env-line-soft flex h-16 shrink-0 items-center border-b ${
          collapsed ? "justify-center" : "gap-2.5 px-5"
        }`}
      >
        <Logo size={26} showText={false} priority />
        {!collapsed && (
          <span className="text-env-cream text-[17px] font-semibold tracking-[-0.01em]">
            Vaultly
          </span>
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
        <button
          type="button"
          onClick={toggle}
          aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
          className={`text-env-cream-dim hover:bg-env-cream-faint hover:text-env-cream mt-1 flex h-9 w-full items-center gap-3 rounded-sm transition-colors ${
            collapsed ? "justify-center px-0" : "px-3"
          }`}
        >
          {collapsed ? (
            <PanelLeftOpen size={16} strokeWidth={1.75} aria-hidden="true" />
          ) : (
            <>
              <PanelLeftClose size={16} strokeWidth={1.75} aria-hidden="true" />
              <span className="text-[13px] font-medium">Collapse</span>
            </>
          )}
        </button>
      </div>
    </aside>
  );
}
