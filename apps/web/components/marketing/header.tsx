"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { Logo } from "@/components/logo";

/**
 * MarketingHeader - the Manifest Bar
 *
 * The chrome is the top edge of the courier envelope: one sealed
 * (hatched) band zoned by vertical hairline rules like a waybill.
 * The routing strip marks the current route the way the system
 * marks every opened thing - cream-strong type over an indigo
 * registration underline. Opening the menu tears the band: the
 * manifest drawer carries a double registration rule and ends in
 * a punched perforation.
 */
export function MarketingHeader() {
  const [open, setOpen] = useState(false);
  const toggleRef = useRef<HTMLButtonElement>(null);
  const pathname = usePathname();

  // The drawer is an in-flow disclosure (not a modal): Escape closes it
  // and hands focus back to the toggle that opened it.
  useEffect(() => {
    if (!open) return;
    const onKeydown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        toggleRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onKeydown);
    return () => window.removeEventListener("keydown", onKeydown);
  }, [open]);

  // Route changes (including browser-back) retire the manifest —
  // adjusted during render rather than in an effect.
  const [lastPathname, setLastPathname] = useState(pathname);
  if (lastPathname !== pathname) {
    setLastPathname(pathname);
    setOpen(false);
  }

  const nav = [
    { href: "/features", label: "Features" },
    { href: "/security", label: "Security" },
    { href: "/pricing", label: "Pricing" },
  ];

  const isCurrent = (href: string) => pathname === href;

  return (
    <header className="env-hatch border-env-line bg-env-ink sticky top-0 z-50 border-b">
      <div className="mx-auto flex h-18 max-w-7xl items-stretch px-4 sm:px-6 lg:px-8">
        {/* Zone 1 - identity, ruled off from the manifest */}
        <Link
          href="/"
          aria-label="Vaultly home"
          className="border-env-line hover:bg-env-cream-faint flex items-center gap-3 border-r pr-4 transition-colors lg:pr-6"
        >
          <Logo size={30} showText={false} priority />
          <span className="text-env-cream text-[17px] font-semibold tracking-[-0.01em]">
            Vaultly
          </span>
        </Link>

        {/* Zone 2 - the routing strip */}
        <nav
          className="hidden flex-1 items-center gap-6 px-4 md:flex lg:gap-9 lg:px-6"
          aria-label="Main"
        >
          {nav.map((item) => {
            const current = isCurrent(item.href);
            return (
              <Link
                key={item.href}
                href={item.href}
                aria-current={current ? "page" : undefined}
                className={`env-num inline-flex h-11 items-center text-[11px] tracking-[0.22em] uppercase transition-colors ${
                  current
                    ? "text-env-cream decoration-env-indigo underline decoration-2 underline-offset-[6px]"
                    : "text-env-cream-mid hover:text-env-cream"
                }`}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>

        {/* Zone 3 - account and seal */}
        <div className="hidden items-center gap-3 pl-4 md:flex lg:gap-4 lg:pl-6">
          <Link
            href="/signin"
            className="env-num text-env-cream-mid hover:text-env-cream inline-flex h-11 items-center text-[11px] tracking-[0.22em] transition-colors"
          >
            Sign in
          </Link>
          <Link
            href="/signup"
            className="env-seal inline-flex h-11 items-center px-5 text-[13px] font-semibold tracking-wide transition-[background-color,transform] hover:scale-[1.02] active:scale-[0.99] lg:px-6"
          >
            Start a vault
          </Link>
        </div>

        <button
          ref={toggleRef}
          onClick={() => setOpen(!open)}
          className="env-num text-env-cream-strong border-env-cream-dim hover:bg-env-cream-faint ml-auto flex h-11 min-w-11 items-center justify-center self-center rounded-sm border px-3 text-[11px] tracking-[0.22em] whitespace-nowrap uppercase transition-colors md:hidden"
          aria-expanded={open}
          aria-label={open ? "Close menu" : "Open menu"}
        >
          {open ? "close" : "menu"}
        </button>
      </div>

      {open && (
        <div className="env-hatch-strong border-env-line mt-1 border-t md:hidden">
          <nav className="mx-auto max-w-7xl px-4 py-4 sm:px-6" aria-label="Mobile">
            {nav.map((item) => {
              const current = isCurrent(item.href);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  onClick={() => setOpen(false)}
                  aria-current={current ? "page" : undefined}
                  className={`env-num flex items-center border-b py-4 text-[12px] tracking-[0.22em] uppercase last:border-0 ${
                    current
                      ? "text-env-cream border-env-line decoration-env-indigo underline decoration-2 underline-offset-[6px]"
                      : "text-env-cream-strong border-env-line-soft"
                  }`}
                >
                  {item.label}
                </Link>
              );
            })}
            <div className="mt-5 mb-3 flex flex-col gap-3">
              <Link
                href="/signin"
                onClick={() => setOpen(false)}
                className="env-num text-env-cream-strong border-env-cream-dim inline-flex h-11 items-center justify-center rounded-sm border text-[12px] tracking-[0.22em] uppercase"
              >
                Sign in
              </Link>
              <Link
                href="/signup"
                onClick={() => setOpen(false)}
                className="env-seal inline-flex h-11 items-center justify-center text-[13px] font-semibold tracking-wide"
              >
                Start a vault
              </Link>
            </div>
          </nav>
          <div className="env-perf h-3.5" aria-hidden="true" />
        </div>
      )}
    </header>
  );
}
