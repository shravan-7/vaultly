import type { Metadata } from "next";
import { PublicShareView } from "@/components/shares/public-share-view";

/**
 * Share Link Page - public
 *
 * Opens a share link for someone without a Vaultly account (ADR-006). The
 * token lives in the URL, so the page is never indexed and never sends a
 * referrer. Values are fetched only when the recipient chooses to open them.
 */
export const metadata: Metadata = {
  title: "Shared secret",
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

export default async function ShareLinkPage({ params }: { params: Promise<{ token: string }> }) {
  const { token } = await params;
  return (
    <main
      id="main"
      className="env-surface env-hatch bg-env-ink font-grotesk text-env-cream flex min-h-screen items-center justify-center px-4 py-12 antialiased"
    >
      <PublicShareView token={token} />
    </main>
  );
}
