"use client";

import Link from "next/link";
import { useSession } from "@/lib/auth";
import { PrimaryCta } from "./cta-button";

/**
 * Auth-aware actions for the public pages
 *
 * Every path into the signup funnel — the hero pill, the mid-scroll
 * link, the closing pair — reads who is visiting. A member doesn't
 * need to found anything: their action is "Open console". The session
 * arrives via SessionBootstrap (marketing layout) for a fresh tab, or
 * in-session for a same-tab walk from the console.
 */

/** The primary pill: the signup CTA, or "Open console" for a member. */
export function AuthAwareCta({
  children,
  className = "",
}: {
  children: React.ReactNode;
  className?: string;
}) {
  const { isAuthenticated } = useSession();
  if (isAuthenticated) {
    return (
      <PrimaryCta href="/dashboard" className={className}>
        Open console
      </PrimaryCta>
    );
  }
  return (
    <PrimaryCta href="/signup" className={className}>
      {children}
    </PrimaryCta>
  );
}

/** The quiet underline link: the signup nudge, or "Open console". */
export function AuthAwareSignupLink({
  children,
  className = "",
}: {
  children: React.ReactNode;
  className?: string;
}) {
  const { isAuthenticated } = useSession();
  if (isAuthenticated) {
    return (
      <Link href="/dashboard" className={className}>
        Open console
      </Link>
    );
  }
  return (
    <Link href="/signup" className={className}>
      {children}
    </Link>
  );
}

/**
 * The secondary "Sign in" link. Hidden for a member by default (their
 * pill already opens the console); `swap` instead turns it into the
 * console link, for pages whose only secondary action is this one.
 */
export function AuthAwareSigninLink({
  className = "",
  whenAuthed = "hide",
}: {
  className?: string;
  whenAuthed?: "hide" | "swap";
}) {
  const { isAuthenticated } = useSession();
  if (isAuthenticated) {
    if (whenAuthed === "hide") return null;
    return (
      <Link href="/dashboard" className={className}>
        Open console
      </Link>
    );
  }
  return (
    <Link href="/signin" className={className}>
      Sign in
    </Link>
  );
}
