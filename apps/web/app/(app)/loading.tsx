/**
 * App Loading - the skeleton every app route opens into
 *
 * Mirrors the page shape (title, rows) in pulse bars rather
 * than a spinner: the shell stays put and the content area says
 * "shaped like this, arriving" instead of "thinking about it".
 */
export default function AppLoading() {
  return (
    <div className="max-w-3xl" role="status" aria-label="Loading">
      {/* The title and its line, then a list */}
      <div className="bg-muted h-10 w-56 animate-pulse rounded-lg" />
      <div className="bg-muted mt-3.5 h-5 w-full max-w-[52ch] animate-pulse rounded-md [animation-delay:100ms]" />
      <div className="mt-10 space-y-3">
        {[0, 1, 2].map((row) => (
          <div
            key={row}
            className="bg-muted h-16 animate-pulse rounded-xl"
            style={{ animationDelay: `${200 + row * 100}ms` }}
          />
        ))}
      </div>
    </div>
  );
}
