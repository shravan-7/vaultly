"use client";

import { useSyncExternalStore } from "react";
import { Logo } from "@/components/logo";
import { CommandPaletteTrigger } from "./command-palette";
import { SidebarNav } from "./sidebar-nav";
import { UserMenu } from "./user-menu";

/**
 * Sidebar - the app's fixed registry
 *
 * A quiet second surface (one step lighter than the working ground)
 * running the full height of the page, ruled off from the content: the
 * brand block, the Search row, the destinations, and the session
 * pinned to the foot. The app is named here and nowhere else.
 *
 * The rail has two widths, flipped from the top bar's control or by
 * dragging the seam: pulling the right edge left past a threshold
 * collapses to the icon width (where the Search row and session
 * reduce to their marks); pulling it right expands again. The only
 * affordance on the seam is its hover line.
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

/** The rail's collapsed state, shared with the top bar's control. */
export function useSidebarCollapsed() {
  return useSyncExternalStore(subscribeToCollapsed, readCollapsed, readCollapsedServer);
}

/** Flip the rail between its two widths. */
export function toggleSidebar() {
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
      className={`bg-env-ink-2 border-env-line sticky top-0 hidden h-dvh shrink-0 border-r transition-[width] duration-200 ease-out lg:flex ${
        collapsed ? "w-[72px]" : "w-64"
      }`}
    >
      <div className="flex min-w-0 flex-1 flex-col">
        <div
          className={`flex h-14 shrink-0 items-center ${
            collapsed ? "justify-center px-0" : "gap-2.5 px-4"
          }`}
        >
          <Logo size={collapsed ? 22 : 24} showText={false} priority />
          {!collapsed && (
            <span className="text-env-cream text-[17px] font-semibold tracking-[-0.01em]">
              Vaultly
            </span>
          )}
        </div>

        <div className="flex-1 overflow-y-auto p-3">
          <div className={collapsed ? "mb-3 flex justify-center" : "mb-3"}>
            <CommandPaletteTrigger variant={collapsed ? "icon" : "row"} />
          </div>
          <SidebarNav collapsed={collapsed} />
        </div>

        <div
          className={`border-env-line-soft flex shrink-0 border-t ${
            collapsed ? "justify-center p-0" : "p-3"
          }`}
        >
          <UserMenu compact={collapsed} />
        </div>
      </div>

      {/* The draggable seam - a hairline that surfaces on hover and a
          col-resize cursor; see onSeamPointerDown above. */}
      <div
        aria-hidden="true"
        onPointerDown={onSeamPointerDown}
        className="group absolute inset-y-0 right-0 z-10 w-1.5 cursor-col-resize touch-none"
      >
        <span className="group-hover:bg-env-cream-faint absolute inset-y-0 right-0 w-px bg-transparent transition-colors" />
      </div>
    </aside>
  );
}
