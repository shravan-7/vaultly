export default function HomePage() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-background text-foreground">
      <main className="flex w-full max-w-4xl flex-col items-center gap-8 p-8 text-center">
        {/* Logo/Brand placeholder */}
        <div className="flex items-center gap-3">
          <div className="flex size-12 items-center justify-center rounded-lg bg-accent text-accent-foreground">
            <svg
              xmlns="http://www.w3.org/2000/svg"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
              className="size-6"
            >
              <path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4" />
            </svg>
          </div>
          <h1 className="text-2xl font-semibold">Vaultly</h1>
        </div>

        {/* Tagline */}
        <p className="max-w-md text-muted-foreground">
          Secure, team-oriented credential and secret sharing platform.
        </p>

        {/* Placeholder for CTA buttons */}
        <div className="flex gap-4">
          <button className="inline-flex items-center justify-center rounded-lg bg-accent px-6 py-2.5 text-sm font-medium text-accent-foreground transition-colors hover:bg-accent-hover active:bg-accent-active">
            Get Started
          </button>
          <button className="inline-flex items-center justify-center rounded-lg border border-border bg-card px-6 py-2.5 text-sm font-medium text-foreground transition-colors hover:bg-muted">
            Learn More
          </button>
        </div>

        {/* Development notice */}
        <div className="mt-12 rounded-lg border border-border-subtle bg-muted/50 px-4 py-3 text-sm text-muted-foreground">
          <p>Initial setup in progress. Design system configured with OKLCH tokens and emerald accent.</p>
        </div>
      </main>
    </div>
  );
}
