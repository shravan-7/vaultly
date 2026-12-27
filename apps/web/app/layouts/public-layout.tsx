import { Outlet } from "@tanstack/react-router";
import { Toaster } from "@/components/app/toast";
import { SourceFooter } from "@/components/source-footer";

/**
 * Public Layout - the pages an emailed or shared link leads to
 *
 * They open signed in or out, on any device (ADR-006). The link's token is in
 * its address, after the #, and these pages never send a referrer.
 */
export function PublicLayout() {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col font-sans antialiased">
      <Toaster />
      <main id="main" className="flex flex-1 items-start justify-center px-4 py-12 sm:items-center">
        <Outlet />
      </main>
      <SourceFooter />
    </div>
  );
}
