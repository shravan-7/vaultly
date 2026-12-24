import type { Metadata } from "next";
import { Toaster } from "@/components/app/toast";
import { SourceFooter } from "@/components/source-footer";

/**
 * Share Link Layout - public
 *
 * Around a share link opened by someone without a Vaultly account (ADR-006).
 * The link's token is in the URL, so its pages are never indexed and never
 * send a referrer.
 */
export const metadata: Metadata = {
  title: "Shared secret",
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

export default function ShareLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col font-sans antialiased">
      <Toaster />
      <main id="main" className="flex flex-1 items-center justify-center px-4 py-12">
        {children}
      </main>
      <SourceFooter />
    </div>
  );
}
