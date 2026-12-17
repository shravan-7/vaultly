/** The vault's badge color as a small square swatch. */
export function VaultSwatch({ color, size = "md" }: { color: string; size?: "md" | "lg" }) {
  return (
    <span
      aria-hidden="true"
      className={`inline-block shrink-0 rounded-[3px] ${size === "lg" ? "size-4" : "size-2.5"}`}
      style={{ backgroundColor: color }}
    />
  );
}
