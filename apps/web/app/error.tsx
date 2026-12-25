"use client";

import Link from "next/link";

/**
 * Error - uncaught error boundary for the public shell
 *
 * The quiet-world crash page: what failed is said plainly, the digest
 * is printed for support, and the two ways onward are offered. No
 * stamps, no scale motion — retry is a normal button.
 *
 * @see apps/web/app/(app)/error.tsx - the in-shell variant
 * @see apps/web/app/global-error.tsx - the layout-level last resort
 */
export default function Error({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <main
      id="main"
      className="bg-background text-foreground flex min-h-screen flex-col items-center justify-center px-4 antialiased"
    >
      <div className="w-full max-w-md text-center">
        <p className="text-error text-sm font-medium">Failed</p>
        <h1 className="mt-6 text-3xl font-semibold tracking-[-0.02em] text-balance">
          This page failed to load.
        </h1>
        <p className="text-muted-foreground mx-auto mt-4 max-w-[44ch] text-base leading-relaxed">
          Something went wrong while rendering it. Nothing you have stored was touched.
          {error.digest && (
            <span className="text-faint font-mono text-sm tabular-nums">
              {" "}
              Reference: {error.digest}
            </span>
          )}
        </p>
        <div className="mt-10 flex flex-col items-center justify-center gap-4 sm:flex-row">
          <button
            type="button"
            onClick={reset}
            className="bg-primary text-primary-foreground hover:bg-primary-hover inline-flex h-11 items-center justify-center rounded-lg px-6 text-base font-medium transition-colors"
          >
            Try again
          </button>
          <Link
            href="/"
            className="text-muted-foreground decoration-brand-line hover:text-foreground inline-flex h-11 items-center justify-center px-6 text-base underline underline-offset-[6px] transition-colors"
          >
            Return home
          </Link>
        </div>
      </div>
    </main>
  );
}
