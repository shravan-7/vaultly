import Link from "next/link";
import { SessionBootstrap } from "@/components/auth/session-bootstrap";
import { AuthAwareSigninLink } from "@/components/marketing/auth-aware-cta";

/**
 * Not Found - a URL the registry doesn't hold
 *
 * The quiet-world 404: what the user typed isn't kept here. The words
 * say what happened and offer the two ways onward (home, and the
 * session's own door — sign in, or the console for a member); no
 * stamps, no scale motion. SessionBootstrap runs because the root
 * layout carries no marketing layout to adopt the cookie session.
 *
 * @see apps/web/app/(app)/not-found.tsx - the in-shell variant
 */
export default function NotFound() {
  return (
    <main
      id="main"
      className="bg-background text-foreground flex min-h-screen flex-col items-center justify-center px-4 antialiased"
    >
      <SessionBootstrap quiet />
      <div className="w-full max-w-md text-center">
        <p className="status-bad">not found</p>
        <h1 className="mt-6 text-3xl font-semibold tracking-[-0.02em] text-balance">
          Nothing is kept at this address.
        </h1>
        <p className="text-muted-foreground mx-auto mt-4 max-w-[44ch] text-[14px] leading-relaxed">
          The page may have been moved, or it never existed. The registry itself is fine.
        </p>
        <div className="mt-10 flex flex-col items-center justify-center gap-4 sm:flex-row">
          <Link
            href="/"
            className="bg-sage-pill text-sage-pill-foreground hover:bg-sage-pill-hover inline-flex h-11 items-center justify-center rounded-lg px-6 text-[14px] font-medium transition-colors"
          >
            Go to the homepage
          </Link>
          <AuthAwareSigninLink
            whenAuthed="swap"
            className="text-muted-foreground decoration-sage-line hover:text-foreground inline-flex h-11 items-center justify-center px-6 text-[14px] underline underline-offset-[6px] transition-colors"
          />
        </div>
      </div>
    </main>
  );
}
