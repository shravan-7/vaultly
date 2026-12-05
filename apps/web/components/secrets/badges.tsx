import type { EnvironmentTag, SecretStatus } from "@/types";

/**
 * Small mono badges for a secret's environment and status. Production reads
 * a step louder (indigo) because mistakes there cost the most; nothing here
 * is red - red is for the irreversible.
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
      className={`env-num inline-flex h-5 shrink-0 items-center rounded-sm border px-1.5 text-[10px] tracking-[0.12em] uppercase ${
        env === "production"
          ? "border-env-indigo-line text-env-indigo-bright"
          : "border-env-line text-env-cream-mid"
      }`}
    >
      {ENV_LABEL[env]}
    </span>
  );
}

export function StatusBadge({ status }: { status: SecretStatus }) {
  if (status === "active") return null;
  return (
    <span className="env-num border-env-cream-dim text-env-cream-strong inline-flex h-5 shrink-0 items-center rounded-sm border border-dashed px-1.5 text-[10px] tracking-[0.12em] uppercase">
      {status}
    </span>
  );
}

export function TagChip({ tag, onClick }: { tag: string; onClick?: () => void }) {
  const className =
    "env-num text-env-cream-mid border-env-line-soft inline-flex h-5 items-center rounded-sm border px-1.5 text-[11px]";
  if (!onClick) return <span className={className}>{tag}</span>;
  return (
    <button
      type="button"
      onClick={onClick}
      className={`${className} hover:border-env-cream-dim hover:text-env-cream transition-colors`}
      aria-label={`Filter by tag ${tag}`}
    >
      {tag}
    </button>
  );
}
