"use client";

import Link from "next/link";
import { Lock, ArrowRight, X, Menu } from "lucide-react";
import { useState } from "react";

export function MarketingHeader() {
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);

  return (
    <nav className="sticky top-0 z-50 border-b border-border bg-card/90 backdrop-blur-md">
      {/* Subtle background treatment */}
      <div className="absolute inset-0 overflow-hidden pointer-events-none">
        <div className="absolute -right-20 top-0 size-60 rounded-full bg-accent/5 blur-[80px]"></div>
      </div>

      <div className="relative mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="flex h-20 items-center justify-between">
          {/* Logo - Amplified scale */}
          <Link href="/" className="group flex items-center gap-3 hover:opacity-90 transition-opacity">
            <div className="flex size-11 items-center justify-center rounded-xl bg-accent text-accent-foreground shadow-lg shadow-accent/20 transition-all group-hover:scale-105 group-hover:shadow-accent/30">
              <Lock className="size-6" strokeWidth={1.5} />
            </div>
            <span className="font-semibold text-xl tracking-tight">Vaultly</span>
          </Link>

          {/* Desktop Navigation links - More prominent */}
          <div className="hidden items-center gap-10 sm:flex">
            <a
              href="#features"
              className="relative text-sm font-medium text-muted-foreground hover:text-foreground transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background rounded-md px-2 py-1 after:content-[''] after:absolute after:-bottom-4 after:left-0 after:w-full after:h-0.5 after:bg-accent after:scale-x-0 after:transition-transform after:hover:scale-x-100"
            >
              Features
            </a>
            <a
              href="#security"
              className="relative text-sm font-medium text-muted-foreground hover:text-foreground transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background rounded-md px-2 py-1 after:content-[''] after:absolute after:-bottom-4 after:left-0 after:w-full after:h-0.5 after:bg-accent after:scale-x-0 after:transition-transform after:hover:scale-x-100"
            >
              Security
            </a>
            <Link
              href="/pricing"
              className="relative text-sm font-medium text-muted-foreground hover:text-foreground transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background rounded-md px-2 py-1 after:content-[''] after:absolute after:-bottom-4 after:left-0 after:w-full after:h-0.5 after:bg-accent after:scale-x-0 after:transition-transform after:hover:scale-x-100"
            >
              Pricing
            </Link>
          </div>

          {/* CTA buttons - Amplified hierarchy */}
          <div className="hidden items-center gap-4 sm:flex">
            <Link
              href="/signin"
              className="px-4 py-2.5 text-sm font-medium text-muted-foreground hover:text-foreground transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background rounded-lg"
            >
              Sign in
            </Link>
            <Link
              href="/signup"
              className="group inline-flex h-12 items-center justify-center gap-2 rounded-xl bg-accent px-6 text-sm font-semibold text-accent-foreground transition-all hover:bg-accent-hover hover:-translate-y-px hover:shadow-lg hover:shadow-accent/25 active:bg-accent-active active:translate-y-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background"
            >
              Get Started
              <ArrowRight className="size-4 transition-transform group-hover:translate-x-1" />
            </Link>
          </div>

          {/* Mobile menu button */}
          <button
            onClick={() => setMobileMenuOpen(!mobileMenuOpen)}
            className="flex size-11 items-center justify-center rounded-xl sm:hidden focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background transition-colors hover:bg-muted/50"
            aria-expanded={mobileMenuOpen}
            aria-label="Toggle menu"
          >
            {mobileMenuOpen ? (
              <X className="size-6" strokeWidth={1.5} />
            ) : (
              <Menu className="size-6" strokeWidth={1.5} />
            )}
          </button>
        </div>
      </div>

      {/* Mobile menu - Slide-out drawer */}
      <div
        className={`fixed inset-y-0 right-0 z-50 w-full max-w-sm transform bg-card border-l border-border shadow-2xl transition-transform duration-300 ease-out sm:hidden ${
          mobileMenuOpen ? "translate-x-0" : "translate-x-full"
        }`}
        aria-hidden={!mobileMenuOpen}
      >
        {/* Backdrop */}
        {mobileMenuOpen && (
          <div
            className="fixed inset-0 bg-background/90 backdrop-blur-sm transition-opacity"
            onClick={() => setMobileMenuOpen(false)}
          />
        )}

        {/* Menu content */}
        <div className="relative flex h-full flex-col">
          {/* Header */}
          <div className="flex items-center justify-between border-b border-border px-4 py-5">
            <Link
              href="/"
              className="flex items-center gap-3"
              onClick={() => setMobileMenuOpen(false)}
            >
              <div className="flex size-10 items-center justify-center rounded-xl bg-accent text-accent-foreground shadow-lg">
                <Lock className="size-5" strokeWidth={1.5} />
              </div>
              <span className="font-semibold text-lg">Vaultly</span>
            </Link>
            <button
              onClick={() => setMobileMenuOpen(false)}
              className="flex size-9 items-center justify-center rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 transition-colors hover:bg-muted/50"
              aria-label="Close menu"
            >
              <X className="size-5" strokeWidth={1.5} />
            </button>
          </div>

          {/* Navigation links */}
          <div className="flex-1 overflow-y-auto px-4 py-6">
            <div className="space-y-1">
              <a
                href="#features"
                className="block rounded-xl px-4 py-3.5 text-base font-medium text-foreground hover:bg-accent/10 transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Features
              </a>
              <a
                href="#security"
                className="block rounded-xl px-4 py-3.5 text-base font-medium text-foreground hover:bg-accent/10 transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Security
              </a>
              <Link
                href="/pricing"
                className="block rounded-xl px-4 py-3.5 text-base font-medium text-foreground hover:bg-accent/10 transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Pricing
              </Link>
              <Link
                href="/security"
                className="block rounded-xl px-4 py-3.5 text-base font-medium text-foreground hover:bg-accent/10 transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Security Overview
              </Link>
              <Link
                href="/contact"
                className="block rounded-xl px-4 py-3.5 text-base font-medium text-foreground hover:bg-accent/10 transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Contact
              </Link>
            </div>
          </div>

          {/* CTA buttons */}
          <div className="border-t border-border px-4 py-6">
            <div className="space-y-3">
              <Link
                href="/signin"
                className="block w-full rounded-xl px-4 py-3 text-center text-sm font-medium text-muted-foreground hover:text-foreground hover:bg-muted/50 transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Sign in
              </Link>
              <Link
                href="/signup"
                className="group inline-flex w-full h-12 items-center justify-center gap-2 rounded-xl bg-accent px-6 text-sm font-semibold text-accent-foreground transition-all hover:bg-accent-hover hover:shadow-lg hover:shadow-accent/25 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background"
                onClick={() => setMobileMenuOpen(false)}
              >
                Get Started
                <ArrowRight className="size-4 transition-transform group-hover:translate-x-1" />
              </Link>
            </div>
          </div>
        </div>
      </div>
    </nav>
  );
}
