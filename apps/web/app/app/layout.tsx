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
 * This is a hybrid Server + Client component layout.
 *
 * @see apps/web/app/app/dashboard/page.tsx - Dashboard
 * @see apps/web/app/app/vaults/ - Vault management
 * @see apps/web/app/app/audit-log/page.tsx - Audit log viewer
 * @see apps/web/app/app/access-requests/page.tsx - Access request management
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
              <a
                href="/app/dashboard"
                className="text-muted-foreground hover:bg-muted hover:text-foreground block rounded-lg px-3 py-2 text-sm"
              >
                Dashboard
              </a>
              <a
                href="/app/vaults"
                className="text-muted-foreground hover:bg-muted hover:text-foreground block rounded-lg px-3 py-2 text-sm"
              >
                Vaults
              </a>
              <a
                href="/app/audit-log"
                className="text-muted-foreground hover:bg-muted hover:text-foreground block rounded-lg px-3 py-2 text-sm"
              >
                Audit Log
              </a>
              <a
                href="/app/access-requests"
                className="text-muted-foreground hover:bg-muted hover:text-foreground block rounded-lg px-3 py-2 text-sm"
              >
                Access Requests
              </a>
              <a
                href="/app/settings"
                className="text-muted-foreground hover:bg-muted hover:text-foreground block rounded-lg px-3 py-2 text-sm"
              >
                Settings
              </a>
            </div>
          </nav>
        </aside>

        {/* Main content area */}
        <main className="flex-1">{children}</main>
      </div>
    </div>
  );
}
