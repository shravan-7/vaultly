import type { EnvironmentTag, SecretStatus } from "@/types";

/**
 * Small mono labels for a secret's environment and status — quiet text,
 * no dots, no stamps (DESIGN.md: state is words in the state's color).
 * Production reads a step louder (lavender, the informational pastel)
 * because mistakes there cost the most; nothing here is red — red is for
 * the irreversible.
 */
const ENV_LABEL: Record<EnvironmentTag, string> = {
  production: "prod",
  staging: "staging",
  development: "dev",
  other: "other",
};

export function EnvBadge({ env }: { env: EnvironmentTag }) {
  return (
    <span
      className={`inline-flex h-5 shrink-0 items-center rounded-md border px-1.5 font-mono text-[11px] tracking-[0.12em] uppercase tabular-nums ${
        env === "production"
          ? "border-lav/40 text-lav"
          : "border-border-subtle text-muted-foreground"
      }`}
    >
      {ENV_LABEL[env]}
    </span>
  );
}

/** A state, said in its color: expired warns, trashed is gone. */
export function StatusBadge({ status }: { status: SecretStatus }) {
  if (status === "active") return null;
  return (
    <span
      className={`microcap h-5 shrink-0 items-center gap-1.5 ${
        status === "expired" ? "text-warning" : "text-error"
      }`}
    >
      {status}
    </span>
  );
}

export function TagChip({ tag, onClick }: { tag: string; onClick?: () => void }) {
  const className =
    "font-mono tabular-nums text-muted-foreground border-border-subtle inline-flex h-5 items-center rounded-md border px-1.5 text-[11px]";
  if (!onClick) return <span className={className}>{tag}</span>;
  return (
    <button
      type="button"
      onClick={onClick}
      className={`${className} hover:border-border hover:text-foreground transition-colors`}
      aria-label={`Filter by tag ${tag}`}
    >
      {tag}
    </button>
  );
}
