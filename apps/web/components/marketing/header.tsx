"use client";

import Link from "next/link";
import { Lock, ArrowRight, X, Menu } from "lucide-react";
import { useState } from "react";

export function MarketingHeader() {
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);

  return (
    <nav className="border-border bg-card/90 sticky top-0 z-50 border-b backdrop-blur-md">
      {/* Subtle background treatment */}
      <div className="pointer-events-none absolute inset-0 overflow-hidden">
        <div className="bg-accent/5 absolute top-0 -right-20 size-60 rounded-full blur-[80px]"></div>
      </div>

      <div className="relative mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="flex h-20 items-center justify-between">
          {/* Logo - Amplified scale */}
          <Link
            href="/"
            className="group flex items-center gap-3 transition-opacity hover:opacity-90"
          >
            <div className="bg-accent text-accent-foreground shadow-accent/20 group-hover:shadow-accent/30 flex size-11 items-center justify-center rounded-xl shadow-lg transition-all group-hover:scale-105">
              <Lock className="size-6" strokeWidth={1.5} />
            </div>
            <span className="text-xl font-semibold tracking-tight">
              Vaultly
            </span>
          </Link>

          {/* Desktop Navigation links - More prominent */}
          <div className="hidden items-center gap-10 sm:flex">
            <a
              href="#features"
              className="text-muted-foreground hover:text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background after:bg-accent relative rounded-md px-2 py-1 text-sm font-medium transition-colors after:absolute after:-bottom-4 after:left-0 after:h-0.5 after:w-full after:scale-x-0 after:transition-transform after:content-[''] after:hover:scale-x-100 focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
            >
              Features
            </a>
            <a
              href="#security"
              className="text-muted-foreground hover:text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background after:bg-accent relative rounded-md px-2 py-1 text-sm font-medium transition-colors after:absolute after:-bottom-4 after:left-0 after:h-0.5 after:w-full after:scale-x-0 after:transition-transform after:content-[''] after:hover:scale-x-100 focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
            >
              Security
            </a>
            <Link
              href="/pricing"
              className="text-muted-foreground hover:text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background after:bg-accent relative rounded-md px-2 py-1 text-sm font-medium transition-colors after:absolute after:-bottom-4 after:left-0 after:h-0.5 after:w-full after:scale-x-0 after:transition-transform after:content-[''] after:hover:scale-x-100 focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
            >
              Pricing
            </Link>
          </div>

          {/* CTA buttons - Amplified hierarchy */}
          <div className="hidden items-center gap-4 sm:flex">
            <Link
              href="/login"
              className="text-muted-foreground hover:text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background rounded-lg px-4 py-2.5 text-sm font-medium transition-colors focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
            >
              Sign in
            </Link>
            <Link
              href="/register"
              className="group bg-accent text-accent-foreground hover:bg-accent-hover hover:shadow-accent/25 active:bg-accent-active focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-12 items-center justify-center gap-2 rounded-xl px-6 text-sm font-semibold transition-all hover:-translate-y-px hover:shadow-lg focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0"
            >
              Get Started
              <ArrowRight className="size-4 transition-transform group-hover:translate-x-1" />
            </Link>
          </div>

          {/* Mobile menu button */}
          <button
            onClick={() => setMobileMenuOpen(!mobileMenuOpen)}
            className="focus-visible:ring-accent/50 focus-visible:ring-offset-background hover:bg-muted/50 flex size-11 items-center justify-center rounded-xl transition-colors focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none sm:hidden"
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
        className={`bg-card border-border fixed inset-y-0 right-0 z-50 w-full max-w-sm transform border-l shadow-2xl transition-transform duration-300 ease-out sm:hidden ${
          mobileMenuOpen ? "translate-x-0" : "translate-x-full"
        }`}
        aria-hidden={!mobileMenuOpen}
      >
        {/* Backdrop */}
        {mobileMenuOpen && (
          <div
            className="bg-background/90 fixed inset-0 backdrop-blur-sm transition-opacity"
            onClick={() => setMobileMenuOpen(false)}
          />
        )}

        {/* Menu content */}
        <div className="relative flex h-full flex-col">
          {/* Header */}
          <div className="border-border flex items-center justify-between border-b px-4 py-5">
            <Link
              href="/"
              className="flex items-center gap-3"
              onClick={() => setMobileMenuOpen(false)}
            >
              <div className="bg-accent text-accent-foreground flex size-10 items-center justify-center rounded-xl shadow-lg">
                <Lock className="size-5" strokeWidth={1.5} />
              </div>
              <span className="text-lg font-semibold">Vaultly</span>
            </Link>
            <button
              onClick={() => setMobileMenuOpen(false)}
              className="focus-visible:ring-accent/50 hover:bg-muted/50 flex size-9 items-center justify-center rounded-xl transition-colors focus-visible:ring-2 focus-visible:outline-none"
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
                className="text-foreground hover:bg-accent/10 block rounded-xl px-4 py-3.5 text-base font-medium transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Features
              </a>
              <a
                href="#security"
                className="text-foreground hover:bg-accent/10 block rounded-xl px-4 py-3.5 text-base font-medium transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Security
              </a>
              <Link
                href="/pricing"
                className="text-foreground hover:bg-accent/10 block rounded-xl px-4 py-3.5 text-base font-medium transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Pricing
              </Link>
              <Link
                href="/security"
                className="text-foreground hover:bg-accent/10 block rounded-xl px-4 py-3.5 text-base font-medium transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Security Overview
              </Link>
              <Link
                href="/contact"
                className="text-foreground hover:bg-accent/10 block rounded-xl px-4 py-3.5 text-base font-medium transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Contact
              </Link>
            </div>
          </div>

          {/* CTA buttons */}
          <div className="border-border border-t px-4 py-6">
            <div className="space-y-3">
              <Link
                href="/login"
                className="text-muted-foreground hover:text-foreground hover:bg-muted/50 block w-full rounded-xl px-4 py-3 text-center text-sm font-medium transition-colors"
                onClick={() => setMobileMenuOpen(false)}
              >
                Sign in
              </Link>
              <Link
                href="/register"
                className="group bg-accent text-accent-foreground hover:bg-accent-hover hover:shadow-accent/25 focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl px-6 text-sm font-semibold transition-all hover:shadow-lg focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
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
