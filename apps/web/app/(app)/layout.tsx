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
import { Sidebar } from "@/components/app/sidebar";
import { Toaster } from "@/components/app/toast";
import { TopBar } from "@/components/app/top-bar";
import { WorkspaceFromLink } from "@/components/app/workspace-from-link";
import { SourceUrlProvider } from "@/components/site-context";
import { getSourceUrl } from "@/lib/site-server";

/**
 * App Layout - the authenticated shell
 *
 * Standard product structure: a full-height sidebar of destinations
 * (brand, search, nav, session) beside the working surface, with the
 * top bar spanning the surface only - workspace switcher, theme toggle,
 * plus the expand control while the rail is collapsed. The bar's width
 * never changes, which is what lets it hold that control; below lg the
 * sidebar's contents move into the bar's drawer. Materials stay in the
 * committed world - charcoal (or paper) ground, one quieter panel tone
 * for chrome, the sage pastel for identity moments - at product
 * register.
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
          <div className="flex min-w-0 flex-1 flex-col">
            <TopBar />
            <OfflineNotice />
            <main id="main" className="flex-1 px-4 py-6 sm:px-6 sm:py-8 lg:px-10 lg:py-10">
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
