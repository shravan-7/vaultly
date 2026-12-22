"use client";

import { useEffect, useRef, useState } from "react";
import { usePathname } from "next/navigation";
import { Menu, PanelLeftClose, PanelLeftOpen, X } from "lucide-react";
import { Logo } from "@/components/logo";
import { CommandPaletteTrigger } from "./command-palette";
import { NotificationBell } from "./notification-bell";
import { SidebarNav } from "./sidebar-nav";
import { toggleSidebar, useSidebarCollapsed } from "./sidebar";
import { UserMenu } from "./user-menu";
import { WorkspaceSwitcher } from "./workspace-switcher";

/**
 * TopBar - the band across the working surface
 *
 * It sits beside (not above) the full-height sidebar and its width
 * never changes, which is why it holds the rail's width control in
 * both states. The rest is the shell's context: the workspace
 * switcher (desktop), the notification bell and, below lg only, the compact session in the
 * corner - on desktop the session stays in the sidebar's foot. The
 * app is named in the sidebar, search lives in the rail.
 *
 * Below lg the sidebar's contents move into the drawer this bar
 * opens: backdrop dismiss, Escape returns focus to the trigger, every
 * navigation retires it.
 */

const iconButton =
  "text-muted-foreground hover:bg-muted hover:text-foreground flex items-center justify-center rounded-lg transition-colors";

export function TopBar() {
  const collapsed = useSidebarCollapsed();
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

  return (
    <>
      <header className="bg-panel border-border sticky top-0 z-40 border-b">
        <div className="flex h-14 items-center gap-1 px-2 sm:px-3">
          {/* Mobile: the drawer toggle */}
          <button
            ref={triggerRef}
            type="button"
            onClick={() => setOpen(!open)}
            aria-expanded={open}
            aria-label={open ? "Close menu" : "Open menu"}
            className={`${iconButton} size-11 lg:hidden`}
          >
            {open ? <X size={18} strokeWidth={1.75} /> : <Menu size={18} strokeWidth={1.75} />}
          </button>

          {/* Desktop: the width control. This bar never animates, so the
 control has nothing to fight - and the sidebar's seam
 offers the same flip as a drag gesture. */}
          <button
            type="button"
            onClick={toggleSidebar}
            aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
            className={`${iconButton} hidden size-8 lg:flex`}
          >
            {collapsed ? (
              <PanelLeftOpen size={16} strokeWidth={1.75} aria-hidden="true" />
            ) : (
              <PanelLeftClose size={16} strokeWidth={1.75} aria-hidden="true" />
            )}
          </button>

          <div className="hidden max-w-[320px] min-w-0 flex-1 pl-1 lg:flex">
            <WorkspaceSwitcher />
          </div>

          {/* The corner: desktop keeps the session in the sidebar's foot;
              below lg it lives here. The theme moved to the user menu. The
              bell (Slice 10.1) is here at every width. */}
          <div className="ml-auto flex items-center gap-1">
            <NotificationBell />
            <div className="lg:hidden">
              <UserMenu compact />
            </div>
          </div>
        </div>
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
            className="bg-panel border-border absolute inset-y-0 left-0 flex w-72 max-w-[85vw] flex-col border-r outline-none"
          >
            <div className="border-border-subtle flex h-14 shrink-0 items-center gap-2.5 border-b px-5">
              <Logo size={24} showText={false} />
              <span className="text-foreground text-[15px] font-semibold tracking-[-0.01em]">
                Vaultly
              </span>
            </div>
            <div className="flex-1 overflow-y-auto p-3">
              <div className="mb-4">
                <CommandPaletteTrigger />
              </div>
              <SidebarNav onNavigate={close} />
            </div>
            <div className="border-border-subtle border-t p-3">
              <WorkspaceSwitcher />
            </div>
          </div>
        </div>
      )}
    </>
  );
}
