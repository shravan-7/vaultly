"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { Menu as MenuIcon, X } from "lucide-react";
import { Logo } from "@/components/logo";
import { ThemeToggle } from "@/components/app/theme-toggle";
import { useSession } from "@/lib/auth";

/**
 * MarketingHeader - the calm top bar
 *
 * One quiet band: the wordmark left, the two public pages, then the theme
 * control, sign in, and the pastel CTA. The current route reads in the
 * sage accent — an underline, nothing louder. The mobile menu is an
 * in-flow disclosure; Escape closes it and hands focus back.
 */
export function MarketingHeader() {
  const [open, setOpen] = useState(false);
  const toggleRef = useRef<HTMLButtonElement>(null);
  const pathname = usePathname();
  const { isAuthenticated } = useSession();

  // Escape closes the disclosure and returns focus to the toggle.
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

  // Route changes (including browser-back) retire the menu —
  // adjusted during render rather than in an effect.
  const [lastPathname, setLastPathname] = useState(pathname);
  if (lastPathname !== pathname) {
    setLastPathname(pathname);
    setOpen(false);
  }

  const nav = [
    { href: "/features", label: "Features" },
    { href: "/security", label: "Security" },
  ];

  const isCurrent = (href: string) => pathname === href;

  return (
    <header className="bg-background/85 border-border-subtle sticky top-0 z-50 border-b backdrop-blur-md">
      <div className="mx-auto flex h-15 max-w-6xl items-center gap-6 px-4 sm:px-6">
        <Link
          href="/"
          aria-label="Vaultly home"
          className="hover:bg-muted flex items-center gap-2.5 rounded-lg py-1.5 pr-3 transition-colors"
        >
          <Logo size={26} showText={false} priority />
          <span className="text-foreground text-[15px] font-semibold tracking-[-0.01em]">
            Vaultly
          </span>
        </Link>

        <nav className="hidden flex-1 items-center gap-1 md:flex" aria-label="Main">
          {nav.map((item) => {
            const current = isCurrent(item.href);
            return (
              <Link
                key={item.href}
                href={item.href}
                aria-current={current ? "page" : undefined}
                className={`text-muted-foreground hover:bg-muted hover:text-foreground inline-flex h-9 items-center rounded-lg px-3 text-[13px] font-medium transition-colors ${
                  current ? "text-sage hover:text-sage" : ""
                }`}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>

        <div className="ml-auto flex items-center gap-2">
          <ThemeToggle />
          <div className="hidden items-center gap-2 md:flex">
            {isAuthenticated ? (
              <Link
                href="/dashboard"
                className="bg-sage-pill text-sage-pill-foreground hover:bg-sage-pill-hover inline-flex h-9 items-center rounded-lg px-4 text-[13px] font-medium transition-colors"
              >
                Open console
              </Link>
            ) : (
              <>
                <Link
                  href="/signin"
                  className="text-muted-foreground hover:bg-muted hover:text-foreground inline-flex h-9 items-center rounded-lg px-3 text-[13px] font-medium transition-colors"
                >
                  Sign in
                </Link>
                <Link
                  href="/signup"
                  className="bg-sage-pill text-sage-pill-foreground hover:bg-sage-pill-hover inline-flex h-9 items-center rounded-lg px-4 text-[13px] font-medium transition-colors"
                >
                  Start a vault
                </Link>
              </>
            )}
          </div>
          <button
            ref={toggleRef}
            onClick={() => setOpen(!open)}
            className="border-border text-muted-foreground hover:bg-muted hover:text-foreground flex h-9 min-w-9 items-center justify-center rounded-lg border px-3 transition-colors md:hidden"
            aria-expanded={open}
            aria-label={open ? "Close menu" : "Open menu"}
          >
            {open ? (
              <X size={16} strokeWidth={1.75} aria-hidden="true" />
            ) : (
              <MenuIcon size={16} strokeWidth={1.75} aria-hidden="true" />
            )}
          </button>
        </div>
      </div>

      {open && (
        <div className="border-border-subtle border-t md:hidden">
          <nav className="mx-auto max-w-6xl px-4 py-3 sm:px-6" aria-label="Mobile">
            {nav.map((item) => {
              const current = isCurrent(item.href);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  onClick={() => setOpen(false)}
                  aria-current={current ? "page" : undefined}
                  className={`flex h-11 items-center rounded-lg px-3 text-[14px] font-medium transition-colors ${
                    current
                      ? "bg-sage-wash text-sage"
                      : "text-muted-foreground hover:bg-muted hover:text-foreground"
                  }`}
                >
                  {item.label}
                </Link>
              );
            })}
            <div className="mt-3 flex flex-col gap-2.5">
              {isAuthenticated ? (
                <Link
                  href="/dashboard"
                  onClick={() => setOpen(false)}
                  className="bg-sage-pill text-sage-pill-foreground inline-flex h-11 items-center justify-center rounded-lg text-[14px] font-medium"
                >
                  Open console
                </Link>
              ) : (
                <>
                  <Link
                    href="/signin"
                    onClick={() => setOpen(false)}
                    className="border-border text-foreground inline-flex h-11 items-center justify-center rounded-lg border text-[14px] font-medium"
                  >
                    Sign in
                  </Link>
                  <Link
                    href="/signup"
                    onClick={() => setOpen(false)}
                    className="bg-sage-pill text-sage-pill-foreground inline-flex h-11 items-center justify-center rounded-lg text-[14px] font-medium"
                  >
                    Start a vault
                  </Link>
                </>
              )}
            </div>
          </nav>
        </div>
      )}
    </header>
  );
}
