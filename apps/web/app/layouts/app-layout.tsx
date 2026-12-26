import { Outlet } from "@tanstack/react-router";
import { IpGate } from "@/components/account/ip-gate";
import { ReverifyDialog } from "@/components/account/reverify-dialog";
import { SessionBootstrap } from "@/components/auth/session-bootstrap";
import { SsoLinkGate } from "@/components/account/sso-link-gate";
import { TwoFactorGate } from "@/components/account/two-factor-gate";
import { VerificationGate } from "@/components/account/verification-gate";
import { CommandPalette } from "@/components/app/command-palette";
import { IdleSignOut } from "@/components/app/idle-sign-out";
import { LiveUpdates } from "@/components/app/live-updates";
import { OfflineNotice } from "@/components/app/offline-notice";
import { PageTop } from "@/components/app/page-top";
import { ShortcutsDialog } from "@/components/app/shortcuts-dialog";
import { Sidebar } from "@/components/app/sidebar";
import { Toaster } from "@/components/app/toast";
import { TopBar } from "@/components/app/top-bar";
import { WorkspaceFromLink } from "@/components/app/workspace-from-link";

/**
 * App Layout - the authenticated shell
 *
 * A sidebar, and the page beside it in one column of one width. PageTop says
 * where you are. The window scrolls, not the page, so the browser's Back
 * returns to where you were. Below lg a bar whose menu has the sidebar takes
 * its place.
 *
 * Session lifecycle (token refresh, 401 recovery) is handled by the session
 * module's request interceptor, wired as the app starts (app/main.tsx), so
 * this layout needs no auth wiring of its own — except one: a fresh tab
 * shares the refresh cookie but not the session, so <SessionBootstrap>
 * adopts it here before the gates and pages below wait on it.
 */
export function AppLayout() {
  return (
    <div className="bg-background text-foreground min-h-dvh font-sans">
      {/* First, so its provider is listening before anything below raises
 a toast as it mounts (a page saying how a return from Google or
 GitHub went): effects run in tree order, and a toast raised
 before then is lost. It portals, so its place here is otherwise
 free. */}
      <Toaster />
      <SessionBootstrap />
      <WorkspaceFromLink />
      <LiveUpdates />
      <IdleSignOut />
      <div className="flex">
        <Sidebar />
        <div className="flex min-h-dvh min-w-0 flex-1 flex-col">
          <TopBar />
          <main
            id="main"
            className="mx-auto w-full max-w-[1256px] flex-1 px-4 pt-6 pb-12 sm:px-8 lg:px-12 lg:pt-10 lg:pb-16"
          >
            <PageTop />
            <OfflineNotice />
            {/* Single sign-on linked first when it's required (Slice 9.4).
 Workspaces need a verified email (Slice 4.1), and owners and
 admins a second factor (Slice 4.5). */}
            <SsoLinkGate>
              <VerificationGate>
                <IpGate>
                  <TwoFactorGate>
                    <Outlet />
                  </TwoFactorGate>
                </IpGate>
              </VerificationGate>
            </SsoLinkGate>
          </main>
        </div>
      </div>
      <CommandPalette />
      <ShortcutsDialog />
      {/* "Confirm it's you" before sensitive actions (Slice 4.4). */}
      <ReverifyDialog />
    </div>
  );
}
