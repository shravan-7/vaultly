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
 * @see apps/web/app/(app)/dashboard/page.tsx - Dashboard
 * @see apps/web/app/(app)/vaults/ - Vault management
 * @see apps/web/app/(app)/audit-log/page.tsx - Audit log viewer
 * @see apps/web/app/(app)/access-requests/page.tsx - Access request management
 */
export default function AppLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="bg-background flex min-h-screen">
      {/* Sidebar - navigation */}
      <aside className="border-border bg-card w-64 border-r">
        <div className="border-border flex h-16 items-center gap-2 border-b px-4">
          <div className="bg-accent text-accent-foreground flex size-8 items-center justify-center rounded">
            <svg
              xmlns="http://www.w3.org/2000/svg"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
              className="size-4"
            >
              <path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4" />
            </svg>
          </div>
          <span className="font-semibold">Vaultly</span>
        </div>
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
  );
}
