import type { Metadata } from "next";
import { SourceFooter } from "@/components/source-footer";
import { VerifyEmailView } from "@/components/account/verify-email-view";

/**
 * Verify Email Page - public
 *
 * Where the verification email's link lands (Slice 2.1). It sits outside the
 * (app) shell so it works signed in or out. The single-use token rides in
 * the URL fragment; the page is never indexed and sends no referrer.
 */
export const metadata: Metadata = {
  title: "Verify your email",
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

export default function VerifyEmailPage() {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col font-sans antialiased">
      <main id="main" className="flex flex-1 items-center justify-center px-4 py-12">
        <VerifyEmailView />
      </main>
      <SourceFooter />
    </div>
  );
}
