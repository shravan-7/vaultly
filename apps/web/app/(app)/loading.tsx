/**
 * App Loading - the skeleton every app route opens into
 *
 * Mirrors the page shape (header, panel, rows) in pulse bars rather
 * than a spinner: the shell stays put and the content area says
 * "shaped like this, arriving" instead of "thinking about it".
 */
export default function AppLoading() {
  return (
    <div className="mx-auto max-w-3xl" role="status" aria-label="Loading">
      {/* Header: title, then the description line */}
      <div className="bg-env-cream-faint h-7 w-44 animate-pulse rounded-sm" />
      <div className="bg-env-cream-faint mt-3.5 h-4 w-full max-w-[52ch] animate-pulse rounded-sm [animation-delay:100ms]" />

      {/* Panel: its heading row, then ruled content rows */}
      <div className="bg-env-ink-2 border-env-line mt-8 animate-pulse rounded-sm border p-6 [animation-delay:200ms] sm:p-8">
        <div className="flex items-start gap-4">
          <div className="bg-env-cream-faint size-10 shrink-0 rounded-sm" />
          <div className="flex-1 space-y-2 pt-1">
            <div className="bg-env-cream-faint h-3.5 w-28 rounded-sm" />
            <div className="bg-env-cream-faint h-3 w-52 max-w-full rounded-sm" />
          </div>
        </div>
        <div className="mt-6 space-y-4">
          {[0, 1, 2].map((row) => (
            <div
              key={row}
              className="bg-env-cream-faint h-3 rounded-sm"
              style={{ width: `${88 - row * 14}%` }}
            />
          ))}
        </div>
      </div>
    </div>
  );
}
