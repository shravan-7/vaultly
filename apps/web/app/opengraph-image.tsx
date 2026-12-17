import { ImageResponse } from "next/og";

/**
 * OpenGraph card - the registry, one glance
 *
 * The link preview says the whole thesis in one look: the wordmark, the
 * line under it, and two quiet registry rows (a label, a state word in
 * color, an expiry) on the charcoal ground. No logos-as-confetti, no
 * gradients — the same world the site lives in.
 */
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";
export const alt = "Vaultly — sealed credential sharing for engineering teams";

export default function OpenGraphImage() {
  return new ImageResponse(
    <div
      style={{
        width: "100%",
        height: "100%",
        display: "flex",
        flexDirection: "column",
        justifyContent: "space-between",
        backgroundColor: "#101318",
        padding: "72px 80px",
        fontFamily: "system-ui, sans-serif",
      }}
    >
      <div style={{ display: "flex", flexDirection: "column", gap: 18 }}>
        <div style={{ display: "flex", alignItems: "baseline", gap: 22 }}>
          <span style={{ fontSize: 84, fontWeight: 700, color: "#e9ebee", letterSpacing: -2 }}>
            Vaultly
          </span>
          <span
            style={{
              fontSize: 22,
              fontWeight: 600,
              color: "#a8c5ab",
              letterSpacing: "0.16em",
              textTransform: "uppercase",
            }}
          >
            kept quietly
          </span>
        </div>
        <div style={{ fontSize: 34, color: "#a0a8ae", maxWidth: 860, lineHeight: 1.35 }}>
          Sealed credential sharing for engineering teams. Self-hosted, open source, and honest
          about what it records.
        </div>
      </div>

      <div
        style={{
          display: "flex",
          flexDirection: "column",
          border: "1px solid rgba(233,235,240,0.14)",
          borderRadius: 14,
          backgroundColor: "#181c22",
          overflow: "hidden",
        }}
      >
        {[
          { label: "root-key · prod", state: "seals in 45 s", stateColor: "#a8c5ab" },
          { label: "breakglass · payments", state: "open recorded", stateColor: "#b6aede" },
          { label: "smtp-relay · staging", state: "expires in 3 days", stateColor: "#d9ac62" },
        ].map((row) => (
          <div
            key={row.label}
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              padding: "20px 32px",
              borderTop: "1px solid rgba(233,235,240,0.07)",
            }}
          >
            <span
              style={{
                fontSize: 24,
                color: "#e9ebee",
                fontFamily: "ui-monospace, monospace",
              }}
            >
              {row.label}
            </span>
            <span
              style={{
                fontSize: 21,
                color: row.stateColor,
                fontFamily: "ui-monospace, monospace",
              }}
            >
              {row.state}
            </span>
          </div>
        ))}
      </div>
    </div>,
    size,
  );
}
