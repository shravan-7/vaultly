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
      <body style={{ margin: 0, background: "#101318", color: "#e9ebee" }}>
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
          <p
            style={{
              margin: 0,
              color: "#d98a90",
              fontSize: "11px",
              letterSpacing: "0.14em",
              textTransform: "uppercase",
            }}
          >
            interrupted
          </p>
          <h1 style={{ margin: "1.5rem 0 0", fontSize: "24px", fontWeight: 600 }}>
            Vaultly stopped working.
          </h1>
          <p
            style={{
              margin: "1rem 0 0",
              maxWidth: "44ch",
              color: "#a0a8ae",
              fontSize: "14px",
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
              background: "#a8c5ab",
              color: "#131a14",
              fontSize: "14px",
              fontWeight: 500,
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
