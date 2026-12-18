/**
 * Loading - route-transition fallback
 *
 * The quiet word while the route arrives. No spinner — the world's
 * surfaces say what is happening, not that something is "thinking".
 */
export default function Loading() {
  return (
    <div
      role="status"
      aria-label="Loading"
      className="flex min-h-screen items-center justify-center antialiased"
    >
      <p className="microcap">opening…</p>
    </div>
  );
}
