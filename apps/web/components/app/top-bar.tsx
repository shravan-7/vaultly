"use client";

import { useEffect, useRef, useState } from "react";
import { usePathname } from "next/navigation";
import { Menu, Search, X } from "lucide-react";
import { CommandPaletteTrigger, openCommandPalette } from "./command-palette";
import { NAV_ENTRIES, areaOf, isCurrentPath } from "./nav-entries";
import { NotificationBell } from "./notification-bell";
import { SidebarNav } from "./sidebar-nav";
import { UserMenu } from "./user-menu";
import { WorkspaceSwitcher } from "./workspace-switcher";

/**
 * TopBar - the bar on a small screen
 *
 * The menu, where you are, search and the notifications. The menu is a drawer
 * with everything the sidebar has: backdrop dismiss, Escape returns focus to
 * the trigger, every navigation retires it. From lg up the sidebar and the
 * PageBar take its place.
 */

const iconButton =
  "text-muted-foreground hover:bg-muted hover:text-foreground flex size-11 shrink-0 items-center justify-center rounded-lg transition-colors";

export function TopBar() {
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const drawerRef = useRef<HTMLDivElement>(null);
  const pathname = usePathname();

  // Route changes (including browser-back) retire the drawer —
  // adjusted during render rather than in an effect.
  const [lastPathname, setLastPathname] = useState(pathname);
  if (lastPathname !== pathname) {
    setLastPathname(pathname);
    setOpen(false);
  }

  // Escape closes the drawer and hands focus back to the trigger;
  // the open drawer owns the page underneath.
  useEffect(() => {
    if (!open) return;
    drawerRef.current?.focus();
    const onKeydown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onKeydown);
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKeydown);
      document.body.style.overflow = "";
    };
  }, [open]);

  const close = () => setOpen(false);

  const place =
    areaOf(pathname)?.label ?? NAV_ENTRIES.find((e) => isCurrentPath(pathname, e.href))?.label;

  return (
    <>
      <header className="bg-background border-border sticky top-0 z-40 flex h-14 items-center gap-1 border-b px-2 lg:hidden">
        <button
          ref={triggerRef}
          type="button"
          onClick={() => setOpen(!open)}
          aria-expanded={open}
          aria-label={open ? "Close menu" : "Open menu"}
          className={iconButton}
        >
          {open ? <X size={18} strokeWidth={1.75} /> : <Menu size={18} strokeWidth={1.75} />}
        </button>
        <span className="text-foreground min-w-0 flex-1 truncate text-[15px] font-semibold">
          {place ?? "Vaultly"}
        </span>
        <button
          type="button"
          onClick={openCommandPalette}
          aria-label="Search"
          className={iconButton}
        >
          <Search size={18} strokeWidth={1.75} aria-hidden="true" />
        </button>
        <NotificationBell />
      </header>

      {open && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <button
            type="button"
            aria-label="Close menu"
            onClick={close}
            className="bg-backdrop absolute inset-0"
          />
          <div
            ref={drawerRef}
            tabIndex={-1}
            role="dialog"
            aria-modal="true"
            aria-label="Main menu"
            className="bg-panel border-border absolute inset-y-0 left-0 flex w-[304px] max-w-[85vw] flex-col gap-3 overflow-y-auto border-r p-3 outline-none"
          >
            <div className="flex shrink-0">
              <WorkspaceSwitcher />
            </div>
            <CommandPaletteTrigger />
            <SidebarNav onNavigate={close} />
            <UserMenu />
          </div>
        </div>
      )}
    </>
  );
}
