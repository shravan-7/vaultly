"use client";

import { useSyncExternalStore } from "react";
import { PanelLeftClose, PanelLeftOpen } from "lucide-react";
import { CommandPaletteTrigger } from "./command-palette";
import { NotificationBell } from "./notification-bell";
import { SidebarNav } from "./sidebar-nav";
import { UserMenu } from "./user-menu";
import { WorkspaceSwitcher } from "./workspace-switcher";

/**
 * Sidebar - the workspace you're in, and all of it a click away
 *
 * On the panel the page's sheet lies on: the workspace (which switches), the
 * notifications, search, the destinations with the vaults by name, and who is
 * signed in at the foot.
 *
 * The rail has two widths, flipped from the button beside the bell or by
 * dragging the seam: pulling the right edge left past a threshold collapses
 * to the icon width; pulling it right expands again. The only affordance on
 * the seam is its hover line.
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

  return (
    <aside
      className={`sticky top-0 hidden h-dvh shrink-0 transition-[width] duration-200 ease-out lg:flex ${
        collapsed ? "w-16" : "w-66"
      }`}
    >
      <div className="flex min-w-0 flex-1 flex-col gap-3.5 overflow-y-auto p-3">
        <div className={`flex items-center gap-0.5 ${collapsed ? "flex-col gap-2" : ""}`}>
          <WorkspaceSwitcher compact={collapsed} />
          <NotificationBell />
          <button
            type="button"
            onClick={toggleSidebar}
            aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
            className="text-muted-foreground hover:bg-muted hover:text-foreground flex size-8 shrink-0 items-center justify-center rounded-lg transition-colors"
          >
            {collapsed ? (
              <PanelLeftOpen size={16} strokeWidth={1.75} aria-hidden="true" />
            ) : (
              <PanelLeftClose size={16} strokeWidth={1.75} aria-hidden="true" />
            )}
          </button>
        </div>
        <CommandPaletteTrigger variant={collapsed ? "icon" : "row"} />
        <SidebarNav collapsed={collapsed} />
        <UserMenu compact={collapsed} />
      </div>

      {/* The draggable seam - a hairline that surfaces on hover and a
 col-resize cursor; see onSeamPointerDown above. */}
      <div
        aria-hidden="true"
        onPointerDown={onSeamPointerDown}
        className="group absolute inset-y-0 right-0 z-10 w-1.5 cursor-col-resize touch-none"
      >
        <span className="group-hover:bg-muted absolute inset-y-0 right-0 w-px bg-transparent transition-colors" />
      </div>
    </aside>
  );
}
