"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Menu, X } from "lucide-react";
import { Logo } from "@/components/logo";
import { CommandPaletteTrigger } from "./command-palette";
import { SidebarNav } from "./sidebar-nav";
import { UserMenu } from "./user-menu";

/**
 * MobileShell - the app below lg
 *
 * A slim top bar (menu, identity, session) with the sidebar's full
 * contents in an overlay drawer: backdrop dismiss, Escape returns focus
 * to the trigger, and every navigation retires the drawer.
 */
export function MobileShell() {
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
      <header className="bg-env-ink-2 border-env-line sticky top-0 z-40 flex h-14 items-center px-2 lg:hidden">
        <button
          ref={triggerRef}
          type="button"
          onClick={() => setOpen(!open)}
          aria-expanded={open}
          aria-label={open ? "Close menu" : "Open menu"}
          className="text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream flex size-11 items-center justify-center rounded-sm transition-colors"
        >
          {open ? <X size={18} strokeWidth={1.75} /> : <Menu size={18} strokeWidth={1.75} />}
        </button>
        <Link href="/dashboard" className="flex items-center gap-2 px-2">
          <Logo size={22} showText={false} />
          <span className="text-env-cream text-[15px] font-semibold tracking-[-0.01em]">
            Vaultly
          </span>
        </Link>
        <div className="ml-auto pr-1">
          <UserMenu compact />
        </div>
      </header>

      {open && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <button
            type="button"
            aria-label="Close menu"
            onClick={close}
            className="absolute inset-0 bg-black/60"
          />
          <div
            ref={drawerRef}
            tabIndex={-1}
            role="dialog"
            aria-modal="true"
            aria-label="Main menu"
            className="bg-env-ink-2 border-env-line absolute inset-y-0 left-0 flex w-72 max-w-[85vw] flex-col border-r outline-none"
          >
            <div className="border-env-line-soft flex h-14 items-center gap-2.5 border-b px-5">
              <Logo size={24} showText={false} />
              <span className="text-env-cream text-[15px] font-semibold tracking-[-0.01em]">
                Vaultly
              </span>
            </div>
            <div className="flex-1 overflow-y-auto p-3">
              <div className="mb-4">
                <CommandPaletteTrigger />
              </div>
              <SidebarNav onNavigate={close} />
            </div>
            <div className="border-env-line-soft border-t p-3">
              <UserMenu />
            </div>
          </div>
        </div>
      )}
    </>
  );
}
