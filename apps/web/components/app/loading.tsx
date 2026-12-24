/** A pulsing placeholder that says so to a screen reader too. */
export function Loading({ className }: { className: string }) {
  return (
    <div className={`animate-pulse ${className}`} aria-busy="true">
      <span role="status" className="sr-only">
        Loading…
      </span>
    </div>
  );
}
