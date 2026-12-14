"use client";

import { useState } from "react";
import Link from "next/link";
import { Menu } from "@base-ui/react/menu";
import { ChevronsUpDown, Code, LogOut, MonitorSmartphone, Settings } from "lucide-react";
import { toast } from "@/components/app/toast";
import { useSourceUrl } from "@/components/site-context";
import { useSession } from "@/lib/auth";

/**
 * UserMenu - the session, pinned to the shell
 *
 * The initials seal (the system's one round object) next to who is signed
 * in; the menu carries the account shortcut and the way out. Signing out
 * is reversible, so it stays an ordinary item - never the red stamp. That
 * includes "Sign out everywhere": every device signs in again, nothing is lost.
 */

function initialsFor(fullName: string, email: string) {
  const parts = fullName.trim().split(/\s+/).filter(Boolean);
  if (parts.length > 0) {
    return parts
      .slice(0, 2)
      .map((part) => part[0])
      .join("")
      .toUpperCase();
  }
  return (email[0] ?? "·").toUpperCase();
}

export function UserMenu({ compact = false }: { compact?: boolean }) {
  const { user, logout, logoutEverywhere } = useSession();
  const sourceUrl = useSourceUrl();
  const [signingOut, setSigningOut] = useState<"here" | "everywhere" | null>(null);

  // Pre-hydration (persisted session not yet read): skeleton bars where
  // the name and address will land, so the block doesn't pop in.
  if (!user) {
    return (
      <div
        aria-hidden="true"
        className={`flex items-center gap-3 ${compact ? "size-11 justify-center" : "w-full p-2"}`}
      >
        <span className="env-seal size-8 shrink-0 opacity-60" />
        {!compact && (
          <span className="min-w-0 flex-1 space-y-1.5">
            <span className="bg-env-cream-faint block h-3 w-24 animate-pulse rounded-sm" />
            <span className="bg-env-cream-faint block h-2.5 w-36 animate-pulse rounded-sm [animation-delay:150ms]" />
          </span>
        )}
      </div>
    );
  }

  const initials = initialsFor(user.fullName || "", user.email);
  const name = user.fullName || user.email;

  const handleSignOut = async () => {
    setSigningOut("here");
    await logout();
  };

  // On failure nothing was revoked: the user stays signed in everywhere, so
  // say so and let them retry instead of pretending.
  const handleSignOutEverywhere = async () => {
    setSigningOut("everywhere");
    try {
      await logoutEverywhere();
    } catch {
      setSigningOut(null);
      toast.error(
        "Couldn't sign out everywhere",
        "You're still signed in on your devices. Try again.",
      );
    }
  };

  return (
    <Menu.Root>
      <Menu.Trigger
        className={`group hover:bg-env-cream-faint flex items-center rounded-sm text-left transition-colors ${
          compact ? "size-11 justify-center" : "w-full gap-3 p-2"
        }`}
      >
        <span className="env-seal size-8 shrink-0 text-[11px] font-semibold tracking-[0.04em] uppercase">
          {initials}
        </span>
        {!compact && (
          <>
            <span className="min-w-0 flex-1">
              <span className="text-env-cream-strong block truncate text-[13px] leading-tight font-medium">
                {name}
              </span>
              <span className="env-num text-env-cream-dim block truncate text-[11px] leading-tight">
                {user.email}
              </span>
            </span>
            <ChevronsUpDown
              size={14}
              strokeWidth={1.75}
              aria-hidden="true"
              className="text-env-cream-dim shrink-0"
            />
          </>
        )}
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner align="start" side="top" sideOffset={8} className="z-50">
          <Menu.Popup className="bg-env-ink-2 border-env-line env-shadow-paper-soft w-60 rounded-sm border p-1.5">
            <Menu.Group>
              <Menu.GroupLabel className="px-3 pt-2 pb-2.5">
                <span className="text-env-cream-strong block truncate text-[13px] font-medium">
                  {name}
                </span>
                <span className="env-num text-env-cream-dim mt-0.5 block truncate text-[11px]">
                  {user.email}
                </span>
              </Menu.GroupLabel>
              <Menu.Separator className="bg-env-line mx-1 mb-1.5 h-px" />
              <Menu.LinkItem
                render={<Link href="/settings" />}
                className="text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream data-[highlighted]:bg-env-cream-faint data-[highlighted]:text-env-cream flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-[13px] font-medium transition-colors outline-none"
              >
                <Settings
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-env-cream-dim"
                />
                Settings
              </Menu.LinkItem>
              {/* AGPL §13: everyone using the instance can get its source. */}
              <Menu.LinkItem
                render={<a href={sourceUrl} target="_blank" rel="noopener noreferrer" />}
                className="text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream data-[highlighted]:bg-env-cream-faint data-[highlighted]:text-env-cream flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-[13px] font-medium transition-colors outline-none"
              >
                <Code
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-env-cream-dim"
                />
                Source code
              </Menu.LinkItem>
              <Menu.Item
                onClick={handleSignOut}
                disabled={signingOut !== null}
                className="text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream data-[highlighted]:bg-env-cream-faint data-[highlighted]:text-env-cream flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-[13px] font-medium transition-colors outline-none data-[disabled]:cursor-default data-[disabled]:opacity-60"
              >
                <LogOut
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-env-cream-dim"
                />
                {signingOut === "here" ? "Signing out" : "Sign out"}
              </Menu.Item>
              <Menu.Item
                onClick={handleSignOutEverywhere}
                disabled={signingOut !== null}
                className="text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream data-[highlighted]:bg-env-cream-faint data-[highlighted]:text-env-cream flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-[13px] font-medium transition-colors outline-none data-[disabled]:cursor-default data-[disabled]:opacity-60"
              >
                <MonitorSmartphone
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-env-cream-dim"
                />
                {signingOut === "everywhere" ? "Signing out everywhere" : "Sign out everywhere"}
              </Menu.Item>
            </Menu.Group>
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  );
}
