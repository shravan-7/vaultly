/**
 * Loading - route-transition fallback
 *
 * The sealed stock with a postmark; data arrives and the page prints.
 * No spinner — the envelope world's surfaces are paper, not widgets.
 */
export default function Loading() {
  return (
    <div
      role="status"
      aria-label="Loading"
      className="env-surface env-hatch flex min-h-screen items-center justify-center antialiased"
    >
      <p className="env-postmark">opening…</p>
    </div>
  );
}
