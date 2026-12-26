import { useState } from "react";
import { Menu } from "@base-ui/react/menu";
import { Code2, Ellipsis, Keyboard, LogOut, MonitorSmartphone } from "lucide-react";
import { openShortcuts } from "@/components/app/shortcuts-dialog";
import { toast } from "@/components/app/toast";
import { useSession } from "@/lib/auth";
import { initialsFor } from "@/lib/initials";
import { useSourceUrl } from "@/lib/source-url";
import { THEME_OPTIONS } from "@/components/app/theme-choice";
import type { ThemeChoice } from "@/lib/theme-choice";
import { useThemeChoice } from "@/hooks/use-theme-choice";

/**
 * UserMenu - the session, pinned to the shell
 *
 * Your initials and name; the menu carries the theme (System / Light / Dark)
 * and the way out. Signing out can be undone by signing in, so it's an
 * ordinary item and not a red one. That includes "Sign out everywhere": every
 * device signs in again, nothing is lost.
 * It also links to this instance's source, as the AGPL asks (§13, ADR-056).
 */

export function UserMenu({ compact = false }: { compact?: boolean }) {
  const { user, logout, logoutEverywhere } = useSession();
  const sourceUrl = useSourceUrl();
  const { choice: themeChoice, choose: chooseTheme } = useThemeChoice();
  const [signingOut, setSigningOut] = useState<"here" | "everywhere" | null>(null);

  // No session yet (the API is away): skeleton bars where the name and
  // address will land, so the block doesn't pop in.
  if (!user) {
    return (
      <div
        aria-hidden="true"
        className={`flex items-center gap-3 ${compact ? "size-11 justify-center" : "min-w-0 flex-1 p-1.5"}`}
      >
        <span className="avatar size-9 shrink-0 opacity-60" />
        {!compact && <span className="bg-muted block h-3 w-24 animate-pulse rounded-sm" />}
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
        className={`group hover:bg-muted flex items-center rounded-lg text-left transition-colors ${
          compact
            ? "size-11 shrink-0 justify-center"
            : "min-h-12 min-w-0 flex-1 gap-3 px-1.5 py-1.5"
        }`}
      >
        <span className="avatar size-9 shrink-0 text-xs font-semibold uppercase">{initials}</span>
        {!compact && (
          <>
            <span className="text-foreground min-w-0 flex-1 truncate text-base font-semibold">
              {name}
            </span>
            <Ellipsis
              size={18}
              strokeWidth={1.75}
              aria-hidden="true"
              className="text-faint shrink-0"
            />
          </>
        )}
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner align="start" side="top" sideOffset={8} className="z-50">
          <Menu.Popup className="bg-panel border-border shadow-card w-60 rounded-lg border p-1.5">
            <Menu.Group>
              <Menu.GroupLabel className="px-3 pt-2 pb-2.5">
                <span className="text-foreground block truncate text-sm font-medium">{name}</span>
                <span className="text-muted-foreground mt-0.5 block truncate text-sm tabular-nums">
                  {user.email}
                </span>
              </Menu.GroupLabel>
              <Menu.Separator className="bg-border mx-1 mb-1.5 h-px" />
              {/* The world the console wears: System / Light / Dark in one
                  pill — menuitemradio semantics ride Base UI, so arrow
                  keys and the check state come along. */}
              <Menu.RadioGroup
                value={themeChoice ?? undefined}
                onValueChange={(value) => chooseTheme(value as ThemeChoice)}
                className="border-border bg-card mx-1 my-1.5 flex items-center gap-0.5 rounded-lg border p-0.5"
              >
                {THEME_OPTIONS.map(({ value, label, icon: Icon }) => (
                  <Menu.RadioItem
                    key={value}
                    value={value}
                    aria-label={label}
                    className="text-muted-foreground data-[highlighted]:bg-muted data-[highlighted]:text-foreground data-[checked]:bg-brand-wash data-[checked]:text-brand flex h-7 flex-1 cursor-pointer items-center justify-center rounded-md transition-colors outline-none"
                  >
                    <Icon size={17} strokeWidth={1.75} aria-hidden="true" />
                  </Menu.RadioItem>
                ))}
              </Menu.RadioGroup>
              <Menu.Separator className="bg-border mx-1 mt-1.5 mb-1.5 h-px" />
              <Menu.Item
                onClick={handleSignOut}
                disabled={signingOut !== null}
                className="text-muted-foreground hover:bg-muted hover:text-foreground data-[highlighted]:bg-muted data-[highlighted]:text-foreground flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-sm font-medium transition-colors outline-none data-[disabled]:cursor-default data-[disabled]:opacity-60"
              >
                <LogOut size={18} strokeWidth={1.75} aria-hidden="true" className="text-faint" />
                {signingOut === "here" ? "Signing out" : "Sign out"}
              </Menu.Item>
              <Menu.Item
                onClick={handleSignOutEverywhere}
                disabled={signingOut !== null}
                className="text-muted-foreground hover:bg-muted hover:text-foreground data-[highlighted]:bg-muted data-[highlighted]:text-foreground flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-sm font-medium transition-colors outline-none data-[disabled]:cursor-default data-[disabled]:opacity-60"
              >
                <MonitorSmartphone
                  size={18}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className="text-faint"
                />
                {signingOut === "everywhere" ? "Signing out everywhere" : "Sign out everywhere"}
              </Menu.Item>
              <Menu.Separator className="bg-border mx-1 my-1.5 h-px" />
              <Menu.Item
                onClick={openShortcuts}
                className="text-muted-foreground hover:bg-muted hover:text-foreground data-[highlighted]:bg-muted data-[highlighted]:text-foreground flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-sm font-medium transition-colors outline-none max-sm:hidden"
              >
                <Keyboard size={18} strokeWidth={1.75} aria-hidden="true" className="text-faint" />
                Keyboard shortcuts
              </Menu.Item>
              <Menu.Item
                render={<a href={sourceUrl} target="_blank" rel="noreferrer" />}
                className="text-muted-foreground hover:bg-muted hover:text-foreground data-[highlighted]:bg-muted data-[highlighted]:text-foreground flex h-9 cursor-pointer items-center gap-3 rounded-sm px-3 text-sm font-medium transition-colors outline-none"
              >
                <Code2 size={18} strokeWidth={1.75} aria-hidden="true" className="text-faint" />
                Source code
              </Menu.Item>
            </Menu.Group>
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  );
}
