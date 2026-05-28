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
export default function AppLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <div className="flex min-h-screen bg-background">
      {/* Sidebar - navigation */}
      <aside className="w-64 border-r border-border bg-card">
        <div className="flex h-16 items-center gap-2 border-b border-border px-4">
          <div className="flex size-8 items-center justify-center rounded bg-accent text-accent-foreground">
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
              className="block rounded-lg px-3 py-2 text-sm text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              Dashboard
            </a>
            <a
              href="/app/vaults"
              className="block rounded-lg px-3 py-2 text-sm text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              Vaults
            </a>
            <a
              href="/app/audit-log"
              className="block rounded-lg px-3 py-2 text-sm text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              Audit Log
            </a>
            <a
              href="/app/access-requests"
              className="block rounded-lg px-3 py-2 text-sm text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              Access Requests
            </a>
            <a
              href="/app/settings"
              className="block rounded-lg px-3 py-2 text-sm text-muted-foreground hover:bg-muted hover:text-foreground"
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
