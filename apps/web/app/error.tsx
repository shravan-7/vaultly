"use client";

import Link from "next/link";

/**
 * Error - uncaught error boundary
 *
 * Rendered in the envelope world: a red stamp (an error is an
 * irreversible recorded fact) and a retry that reloads the route.
 *
 * @see apps/web/app/not-found.tsx - Missing-page boundary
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
      className="env-surface env-hatch text-env-cream flex min-h-screen flex-col items-center justify-center px-4 antialiased"
    >
      <div className="w-full max-w-md text-center">
        <p className="env-stamp mx-auto px-4 py-2 text-[12px]">undelivered</p>
        <h1 className="mt-8 text-3xl font-semibold tracking-[-0.02em] text-balance">
          This page failed to arrive.
        </h1>
        <p className="env-num text-env-cream-mid mx-auto mt-4 max-w-[40ch] text-[13px] leading-relaxed">
          Something went wrong while rendering.{" "}
          {error.digest && <span className="text-env-cream-dim">ref {error.digest} · </span>}
          The details were logged to the console.
        </p>
        <div className="mt-10 flex flex-col items-center justify-center gap-4 sm:flex-row">
          <button
            type="button"
            onClick={reset}
            className="env-seal inline-flex h-12 items-center justify-center px-6 text-sm font-semibold tracking-wide transition-transform hover:scale-[1.02] active:scale-[0.99]"
          >
            Try again
          </button>
          <Link
            href="/"
            className="env-num text-env-cream-mid decoration-env-indigo-line hover:text-env-cream inline-flex h-12 items-center justify-center px-6 text-sm underline underline-offset-[6px] transition-colors"
          >
            Return home
          </Link>
        </div>
      </div>
    </main>
  );
}
