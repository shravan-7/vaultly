"use client";

import Link from "next/link";
import { useState } from "react";
import { Logo } from "@/components/logo";

export function MarketingHeader() {
  const [open, setOpen] = useState(false);

  const nav = [
    { href: "/features", label: "Features" },
    { href: "/security", label: "Security" },
    { href: "/pricing", label: "Pricing" },
  ];

  return (
    <header className="env-surface sticky top-0 z-50 border-b border-[var(--env-line)] bg-[var(--env-ink)]">
      <div className="mx-auto flex h-16 max-w-7xl items-center justify-between px-4 sm:px-6 lg:px-8">
        <Link
          href="/"
          className="flex items-center gap-3 transition-opacity hover:opacity-90"
          aria-label="Vaultly home"
        >
          <Logo size={30} showText={false} />
          <span className="text-[17px] font-semibold tracking-[-0.01em] text-[var(--env-cream)]">
            Vaultly
          </span>
          <span className="env-num ml-1 hidden text-[10px] tracking-[0.22em] text-[rgba(244,245,242,0.58)] uppercase sm:inline">
            sealed
          </span>
        </Link>

        <nav className="hidden items-center gap-8 sm:flex" aria-label="Main">
          {nav.map((item) => (
            <Link
              key={item.href}
              href={item.href}
              className="env-num text-[12px] tracking-[0.18em] text-[rgba(244,245,242,0.65)] uppercase transition-colors hover:text-[var(--env-cream)]"
            >
              {item.label}
            </Link>
          ))}
        </nav>

        <div className="hidden items-center gap-3 sm:flex">
          <Link
            href="/signin"
            className="inline-flex h-10 items-center px-4 text-sm text-[rgba(244,245,242,0.75)] transition-colors hover:text-[var(--env-cream)]"
          >
            Sign in
          </Link>
          <Link
            href="/signup"
            className="env-seal inline-flex h-10 items-center px-5 text-[13px] font-semibold tracking-wide transition-transform hover:scale-[1.02] active:scale-[0.99]"
          >
            Start free
          </Link>
        </div>

        <button
          onClick={() => setOpen(!open)}
          className="env-num flex size-10 items-center justify-center rounded-sm border border-[var(--env-line)] text-[11px] tracking-[0.18em] text-[rgba(244,245,242,0.7)] uppercase sm:hidden"
          aria-expanded={open}
          aria-label={open ? "Close menu" : "Open menu"}
        >
          {open ? "close" : "menu"}
        </button>
      </div>

      {open && (
        <div className="env-hatch-strong border-t border-[var(--env-line)] sm:hidden">
          <nav className="mx-auto max-w-7xl px-4 py-4 sm:px-6" aria-label="Mobile">
            {nav.map((item) => (
              <Link
                key={item.href}
                href={item.href}
                onClick={() => setOpen(false)}
                className="env-num block border-b border-[var(--env-line-soft)] py-4 text-[13px] tracking-[0.18em] text-[rgba(244,245,242,0.8)] uppercase last:border-0"
              >
                {item.label}
              </Link>
            ))}
            <div className="mt-4 grid grid-cols-2 gap-3 pb-2">
              <Link
                href="/signin"
                onClick={() => setOpen(false)}
                className="inline-flex h-11 items-center justify-center rounded-sm border border-[var(--env-line)] text-sm text-[rgba(244,245,242,0.8)]"
              >
                Sign in
              </Link>
              <Link
                href="/signup"
                onClick={() => setOpen(false)}
                className="env-seal inline-flex h-11 items-center justify-center text-[13px] font-semibold tracking-wide"
              >
                Start free
              </Link>
            </div>
          </nav>
        </div>
      )}
    </header>
  );
}
