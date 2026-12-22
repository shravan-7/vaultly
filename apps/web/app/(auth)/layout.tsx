import { SourceFooter } from "@/components/source-footer";

/**
 * Auth Layout - Authentication pages (signin, signup)
 *
 * Full-page structure for authentication flows: the quiet ground with
 * the form centered in a flat card. Pages within this route group
 * provide only the card's content; each route carries its own
 * metadata in its layout, so no title leaks across the group.
 *
 * SessionBootstrap (quiet) adopts the cookie session so the pages can
 * send an already-signed-in visitor straight to where they were
 * headed, instead of offering a form they don't need.
 *
 * @see apps/web/app/(auth)/signin/page.tsx - Login page
 * @see apps/web/app/(auth)/signup/page.tsx - Registration page
 */
export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col font-sans antialiased">
      <main id="main" className="flex flex-1 flex-col">
        <div className="relative flex flex-1 items-center justify-center px-4 py-12">
          <div className="w-full max-w-md">{children}</div>
        </div>
      </main>
      <SourceFooter />
    </div>
  );
}
