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
      className="env-surface env-hatch text-env-cream flex min-h-screen flex-col items-center justify-center px-4 antialiased"
    >
      <div className="w-full max-w-md text-center">
        <p className="env-stamp mx-auto px-4 py-2 text-[12px]">not found</p>
        <h1 className="mt-8 text-3xl font-semibold tracking-[-0.02em] text-balance">
          This envelope has no address.
        </h1>
        <p className="env-num text-env-cream-mid mx-auto mt-4 max-w-[40ch] text-[13px] leading-relaxed">
          The page you asked for isn&apos;t in the registry. It may have been moved, expired, or
          never existed.
        </p>
        <div className="mt-10 flex flex-col items-center justify-center gap-4 sm:flex-row">
          <Link
            href="/"
            className="env-seal inline-flex h-12 items-center justify-center px-6 text-sm font-semibold tracking-wide transition-transform hover:scale-[1.02] active:scale-[0.99]"
          >
            Return to sender
          </Link>
          <Link
            href="/signin"
            className="env-num text-env-cream-mid decoration-env-indigo-line hover:text-env-cream inline-flex h-12 items-center justify-center px-6 text-sm underline underline-offset-[6px] transition-colors"
          >
            Sign in
          </Link>
        </div>
      </div>
    </main>
  );
}
