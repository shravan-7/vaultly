import { Mark } from "@/components/app/mark";
import type { EnvironmentTag, SecretStatus } from "@/types";

/**
 * Small labels for a secret's environment and status. Production is in
 * lavender because mistakes there cost the most; nothing here is red unless
 * it's gone. "Other" says nothing about a secret, so it isn't shown.
 */
const ENV_LABEL: Record<EnvironmentTag, string | null> = {
  production: "Production",
  staging: "Staging",
  development: "Development",
  other: null,
};

export function EnvBadge({ env }: { env: EnvironmentTag }) {
  const label = ENV_LABEL[env];
  return label && <Mark tone={env === "production" ? "lav" : "quiet"}>{label}</Mark>;
}

/** A state, said in its color: expired warns, trashed is gone. */
export function StatusBadge({ status }: { status: SecretStatus }) {
  if (status === "active") return null;
  return <Mark tone={status === "expired" ? "warning" : "error"}>{status}</Mark>;
}

export function TagChip({ tag, onClick }: { tag: string; onClick?: () => void }) {
  const className =
    "text-muted-foreground border-border inline-flex h-5 items-center rounded-md border px-1.5 text-[12px]";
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
