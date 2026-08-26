import Link from "next/link";
import { AppHeader } from "@/components/app-header";

/**
 * App Layout - Authenticated application shell
 *
 * This layout wraps all authenticated pages with:
 * - Sidebar navigation
 * - Top bar with user menu
 * - WebSocket connection provider
 * - Workspace context
 *
 * Session lifecycle (token refresh, 401 recovery) is handled by the session
 * module's request interceptor, wired at the root via <SessionProvider>, so
 * this layout needs no auth wiring of its own.
 *
 * @see apps/web/app/(app)/dashboard/page.tsx - Dashboard
 * @see apps/web/app/(app)/vaults/ - Vault management
 * @see apps/web/app/(app)/audit-log/page.tsx - Audit log viewer
 * @see apps/web/app/(app)/access-requests/page.tsx - Access request management
 */
export default function AppLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="bg-background flex min-h-screen flex-col">
      <AppHeader />
      <div className="flex flex-1">
        {/* Sidebar - navigation */}
        <aside className="border-border bg-card w-64 border-r">
          <nav className="p-2">
            <div className="space-y-1">
              <Link
                href="/dashboard"
                className="text-muted-foreground hover:bg-muted hover:text-foreground block rounded-lg px-3 py-2 text-sm"
              >
                Dashboard
              </Link>
              <Link
                href="/vaults"
                className="text-muted-foreground hover:bg-muted hover:text-foreground block rounded-lg px-3 py-2 text-sm"
              >
                Vaults
              </Link>
              <Link
                href="/audit-log"
                className="text-muted-foreground hover:bg-muted hover:text-foreground block rounded-lg px-3 py-2 text-sm"
              >
                Audit Log
              </Link>
              <Link
                href="/access-requests"
                className="text-muted-foreground hover:bg-muted hover:text-foreground block rounded-lg px-3 py-2 text-sm"
              >
                Access Requests
              </Link>
              <Link
                href="/settings"
                className="text-muted-foreground hover:bg-muted hover:text-foreground block rounded-lg px-3 py-2 text-sm"
              >
                Settings
              </Link>
            </div>
          </nav>
        </aside>

        {/* Main content area */}
        <main id="main" className="flex-1">
          {children}
        </main>
      </div>
    </div>
  );
}
