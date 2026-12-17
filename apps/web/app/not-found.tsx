import Link from "next/link";

/**
 * Not Found - 404, as mail returned to sender
 *
 * @see apps/web/app/page.tsx - Homepage
 */
export default function NotFound() {
  return (
    <main
      id="main"
      className="text-foreground flex min-h-screen flex-col items-center justify-center px-4 antialiased"
    >
      <div className="w-full max-w-md text-center">
        <p className="status-bad mx-auto px-4 py-2 text-[12px]">not found</p>
        <h1 className="mt-8 text-3xl font-semibold tracking-[-0.02em] text-balance">
          This envelope has no address.
        </h1>
        <p className="text-muted-foreground mx-auto mt-4 max-w-[40ch] font-mono text-[13px] leading-relaxed tabular-nums">
          The page you asked for isn&apos;t in the registry. It may have been moved, expired, or
          never existed.
        </p>
        <div className="mt-10 flex flex-col items-center justify-center gap-4 sm:flex-row">
          <Link
            href="/"
            className="sage-avatar inline-flex h-12 items-center justify-center px-6 text-sm font-semibold tracking-wide transition-transform hover:scale-[1.02] active:scale-[0.99]"
          >
            Return to sender
          </Link>
          <Link
            href="/signin"
            className="text-muted-foreground decoration-sage-line hover:text-foreground inline-flex h-12 items-center justify-center px-6 font-mono text-sm tabular-nums underline underline-offset-[6px] transition-colors"
          >
            Sign in
          </Link>
        </div>
      </div>
    </main>
  );
}
