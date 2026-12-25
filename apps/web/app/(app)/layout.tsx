import { Suspense } from "react";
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
import { Sidebar } from "@/components/app/sidebar";
import { Toaster } from "@/components/app/toast";
import { TopBar } from "@/components/app/top-bar";
import { WorkspaceFromLink } from "@/components/app/workspace-from-link";
import { SourceUrlProvider } from "@/components/site-context";
import { getSourceUrl } from "@/lib/site-server";

/**
 * App Layout - the authenticated shell
 *
 * A sidebar, and the page beside it in one column of one width. PageTop says
 * where you are. The window scrolls, not the page, so the browser's Back
 * returns to where you were. Below lg a bar whose menu has the sidebar takes
 * its place.
 *
 * Session lifecycle (token refresh, 401 recovery) is handled by the session
 * module's request interceptor, wired at the root via <SessionProvider>, so
 * this layout needs no auth wiring of its own — except one: a fresh tab
 * shares the refresh cookie but not the session, so <SessionBootstrap>
 * adopts it here before the gates and pages below wait on it.
 *
 * @see apps/web/app/(app)/dashboard/page.tsx - Dashboard (landing page)
 * @see apps/web/app/(app)/vaults/ - Vault management
 * @see apps/web/app/(app)/audit-log/page.tsx - Audit log viewer
 * @see apps/web/app/(app)/access-requests/page.tsx - Access request management
 * @see apps/web/app/(app)/settings/ - Settings sections
 */
export default async function AppLayout({ children }: { children: React.ReactNode }) {
  // The user menu links to this instance's source (AGPL §13, ADR-056).
  const sourceUrl = await getSourceUrl();
  return (
    <SourceUrlProvider sourceUrl={sourceUrl}>
      <div className="bg-background text-foreground min-h-dvh font-sans">
        {/* First, so its provider is listening before anything below raises
 a toast as it mounts (a page saying how a return from Google or
 GitHub went): effects run in tree order, and a toast raised
 before then is lost. It portals, so its place here is otherwise
 free. */}
        <Toaster />
        <SessionBootstrap />
        <Suspense>
          <WorkspaceFromLink />
        </Suspense>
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
                    <TwoFactorGate>{children}</TwoFactorGate>
                  </IpGate>
                </VerificationGate>
              </SsoLinkGate>
            </main>
          </div>
        </div>
        <CommandPalette />
        {/* "Confirm it's you" before sensitive actions (Slice 4.4). */}
        <ReverifyDialog />
      </div>
    </SourceUrlProvider>
  );
}
