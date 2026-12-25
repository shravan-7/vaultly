"use client";

/**
 * Global Error - the layout-level last resort
 *
 * Renders only when the root layout itself throws, so it ships its own
 * html/body and inline styles: no fonts, no CSS variables, no
 * assumptions about what survived. One honest line and a reload.
 *
 * @see apps/web/app/error.tsx - the normal error boundary
 */
export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <html lang="en">
      <body style={{ margin: 0, background: "#0f1115", color: "#eff1f5" }}>
        <main
          style={{
            minHeight: "100vh",
            display: "flex",
            flexDirection: "column",
            alignItems: "center",
            justifyContent: "center",
            padding: "0 1rem",
            fontFamily: "system-ui, sans-serif",
            textAlign: "center",
          }}
        >
          <h1 style={{ margin: 0, fontSize: "30px", fontWeight: 600 }}>Vaultly stopped working.</h1>
          <p
            style={{
              margin: "1rem 0 0",
              maxWidth: "44ch",
              color: "#a3a9b6",
              fontSize: "15px",
              lineHeight: 1.6,
            }}
          >
            Nothing you stored was changed. Try again. If it keeps failing, tell whoever runs this
            Vaultly{error.digest ? `, with this reference: ${error.digest}` : "."}
          </p>
          <button
            type="button"
            onClick={reset}
            style={{
              marginTop: "2.5rem",
              height: "44px",
              padding: "0 1.5rem",
              borderRadius: "10px",
              border: "none",
              background: "#8fb0ff",
              color: "#0c1530",
              fontSize: "15px",
              fontWeight: 600,
              cursor: "pointer",
            }}
          >
            Try again
          </button>
        </main>
      </body>
    </html>
  );
}
