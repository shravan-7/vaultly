"use client";

import { useState } from "react";
import Link from "next/link";
import { Menu } from "@base-ui/react/menu";
import { ChevronsUpDown, LogOut, Settings } from "lucide-react";
import { useSession } from "@/lib/auth";

/**
 * UserMenu - the session, pinned to the shell
 *
 * The initials seal (the system's one round object) next to who is signed
 * in; the menu carries the account shortcut and the way out. Signing out
 * is reversible, so it stays an ordinary item - never the red stamp.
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
  const { user, logout } = useSession();
  const [signingOut, setSigningOut] = useState(false);

  if (!user) {
    return (
      <span
        className="env-seal size-8 text-[11px] font-semibold tracking-[0.04em] uppercase opacity-70"
        aria-hidden="true"
      />
    );
  }

  const initials = initialsFor(user.fullName || "", user.email);
  const name = user.fullName || user.email;

  const handleSignOut = async () => {
    setSigningOut(true);
    await logout();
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
            <Menu.Item
              onClick={handleSignOut}
              disabled={signingOut}
              className="text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream data-[highlighted]:bg-env-cream-faint data-[highlighted]:text-env-cream flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-[13px] font-medium transition-colors outline-none data-[disabled]:cursor-default data-[disabled]:opacity-60"
            >
              <LogOut
                size={16}
                strokeWidth={1.75}
                aria-hidden="true"
                className="text-env-cream-dim"
              />
              {signingOut ? "Signing out" : "Sign out"}
            </Menu.Item>
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  );
}
