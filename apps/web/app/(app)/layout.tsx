import { CommandPalette } from "@/components/app/command-palette";
import { MobileShell } from "@/components/app/mobile-shell";
import { Sidebar } from "@/components/app/sidebar";
import { Toaster } from "@/components/app/toast";

/**
 * App Layout - the authenticated shell
 *
 * Standard product structure: a fixed sidebar (identity, the five
 * destinations, the session) beside the working surface; below lg the
 * sidebar's contents move into a top bar plus overlay drawer. Materials
 * stay in the committed world - ink ground, one quieter panel tone for
 * chrome, the seal for identity moments - at product register.
 *
 * Session lifecycle (token refresh, 401 recovery) is handled by the session
 * module's request interceptor, wired at the root via <SessionProvider>, so
 * this layout needs no auth wiring of its own.
 *
 * @see apps/web/app/(app)/dashboard/page.tsx - Dashboard (landing page)
 * @see apps/web/app/(app)/vaults/ - Vault management
 * @see apps/web/app/(app)/audit-log/page.tsx - Audit log viewer
 * @see apps/web/app/(app)/access-requests/page.tsx - Access request management
 * @see apps/web/app/(app)/settings/page.tsx - Settings
 */
export default function AppLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="env-surface bg-env-ink font-grotesk text-env-cream min-h-dvh">
      <MobileShell />
      <div className="flex">
        <Sidebar />
        <main id="main" className="min-w-0 flex-1 px-4 py-6 sm:px-6 sm:py-8 lg:px-10 lg:py-10">
          {children}
        </main>
      </div>
      <CommandPalette />
      <Toaster />
    </div>
  );
}
