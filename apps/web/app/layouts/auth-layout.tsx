import { Outlet } from "@tanstack/react-router";
import { SourceFooter } from "@/components/source-footer";

/**
 * Auth Layout - signing in and up, and the ways back into an account
 *
 * The quiet ground with the form in its middle. Who may see which page is
 * decided before it opens (app/router.tsx).
 */
export function AuthLayout() {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col font-sans antialiased">
      <main id="main" className="flex flex-1 flex-col">
        <div className="relative flex flex-1 items-start justify-center px-4 py-12 sm:items-center">
          <div className="w-full max-w-[400px]">
            <Outlet />
          </div>
        </div>
      </main>
      <SourceFooter />
    </div>
  );
}
