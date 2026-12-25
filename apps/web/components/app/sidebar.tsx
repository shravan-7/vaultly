"use client";

import { useSyncExternalStore } from "react";
import { PanelLeftClose, PanelLeftOpen } from "lucide-react";
import { SearchButton } from "./command-palette";
import { NotificationBell } from "./notification-bell";
import { SidebarNav } from "./sidebar-nav";
import { SidebarNewSecret } from "./sidebar-new-secret";
import { sidebarButton } from "./styles";
import { UserMenu } from "./user-menu";
import { WorkspaceSwitcher } from "./workspace-switcher";

/**
 * Sidebar - the workspace you're in, and all of it a click away
 *
 * The workspace (which switches), search and the notifications; "New secret",
 * from any page; the destinations with the vaults by name; and who is signed
 * in at the foot.
 *
 * It folds to a rail of icons, with the button at the foot or by dragging its
 * edge past a threshold; dragging back opens it.
 *
 * The collapsed state is read from localStorage through
 * useSyncExternalStore (server snapshot: expanded); the seam writes
 * the store and pings it with an event, and cross-tab changes arrive
 * via the storage event.
 */

const COLLAPSED_KEY = "vaultly.sidebar-collapsed";
const COLLAPSED_EVENT = "vaultly:sidebar-collapsed";

/** How far the seam must travel before the width flips. */
const DRAG_THRESHOLD = 28;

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

/** The rail's collapsed state. */
function useSidebarCollapsed() {
  return useSyncExternalStore(subscribeToCollapsed, readCollapsed, readCollapsedServer);
}

/** Flip the rail between its two widths. */
function toggleSidebar() {
  localStorage.setItem(COLLAPSED_KEY, readCollapsed() ? "0" : "1");
  window.dispatchEvent(new Event(COLLAPSED_EVENT));
}

export function Sidebar() {
  const collapsed = useSidebarCollapsed();

  // Drag the seam left to collapse, right to expand. The gesture ends
  // the moment the width flips; anything short of the threshold is a
  // scratch, not a command.
  const onSeamPointerDown = (event: React.PointerEvent<HTMLDivElement>) => {
    event.preventDefault();
    const startX = event.clientX;
    const wasCollapsed = collapsed;
    const cleanup = () => {
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", cleanup);
      window.removeEventListener("pointercancel", cleanup);
    };
    const onMove = (moveEvent: PointerEvent) => {
      const dx = moveEvent.clientX - startX;
      if ((!wasCollapsed && dx <= -DRAG_THRESHOLD) || (wasCollapsed && dx >= DRAG_THRESHOLD)) {
        toggleSidebar();
        cleanup();
      }
    };
    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", cleanup);
    window.addEventListener("pointercancel", cleanup);
  };

  const fold = (
    <button
      type="button"
      onClick={toggleSidebar}
      aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
      className={sidebarButton}
    >
      {collapsed ? (
        <PanelLeftOpen size={18} strokeWidth={1.75} aria-hidden="true" />
      ) : (
        <PanelLeftClose size={18} strokeWidth={1.75} aria-hidden="true" />
      )}
    </button>
  );

  return (
    <aside
      className={`bg-side border-border sticky top-0 hidden h-dvh shrink-0 border-r transition-[width] duration-200 ease-out lg:flex ${
        collapsed ? "w-[73px]" : "w-68"
      }`}
    >
      <div
        className={`flex min-w-0 flex-1 flex-col gap-3.5 overflow-x-hidden overflow-y-auto px-3.5 py-4 ${collapsed ? "items-center" : ""}`}
      >
        <div className={`flex items-center ${collapsed ? "flex-col gap-1" : ""}`}>
          <WorkspaceSwitcher compact={collapsed} />
          <SearchButton />
          <NotificationBell />
        </div>
        <SidebarNewSecret compact={collapsed} />
        <SidebarNav collapsed={collapsed} />
        <div className={`flex items-center gap-1 ${collapsed ? "flex-col" : ""}`}>
          <UserMenu compact={collapsed} />
          {fold}
        </div>
      </div>

      {/* The draggable seam - a hairline that surfaces on hover and a
 col-resize cursor; see onSeamPointerDown above. */}
      <div
        aria-hidden="true"
        onPointerDown={onSeamPointerDown}
        className="group absolute inset-y-0 right-0 z-10 w-1.5 cursor-col-resize touch-none"
      >
        <span className="group-hover:bg-brand absolute inset-y-0 right-0 w-px bg-transparent transition-colors" />
      </div>
    </aside>
  );
}
