import type { Metadata } from "next";
import { ConfirmEmailView } from "@/components/account/confirm-email-view";

/**
 * Confirm Email Page - public
 *
 * Where the link sent to a new address lands (Slice 7.2). Outside the (app)
 * shell, so it works signed in or out and on another device. The token
 * rides in the URL fragment; the page is never indexed and sends no
 * referrer.
 */
export const metadata: Metadata = {
  title: "Confirm your new email",
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

export default function ConfirmEmailPage() {
  return (
    <main
      id="main"
      className="bg-background text-foreground flex min-h-screen items-center justify-center px-4 py-12 font-sans antialiased"
    >
      <ConfirmEmailView />
    </main>
  );
}
