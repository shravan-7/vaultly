import { useState } from "react";
import { Link } from "@/components/link";
import { HeartPulse, RotateCw } from "lucide-react";
import { EmptyState, LoadError, PageHeader, buttonStyles, fieldStyles } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { When } from "@/components/app/when";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { formatDate, relativeDays } from "@/lib/format";
import { useSecretHealth } from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import { useCan } from "@/lib/workspace/permissions";
import type { SecretHealth } from "@/types";

type Problem = "overdue" | "reused" | "weak" | "old";

const PROBLEMS: { value: Problem; label: string; has: (s: SecretHealth) => boolean }[] = [
  { value: "overdue", label: "Overdue to change", has: (s) => s.overdue },
  { value: "reused", label: "Reused", has: (s) => s.reusedCount > 0 },
  { value: "weak", label: "Weak", has: (s) => s.weak },
  { value: "old", label: "Over a year old", has: (s) => s.old },
];

/** How many rows are drawn at first, and with each "Show more". */
const PAGE = 50;

/**
 * HealthView - secrets whose values should change (ADR-089)
 *
 * The API checks the values and answers only with what's wrong, so nothing
 * here reveals one. It covers the vaults the reader can open, and says so.
 */
export function HealthView() {
  return (
    <div>
      <PageHeader
        title="Health"
        description="Secrets worth changing, from every vault you can open. Change the value where it's used, then here."
      />
      <WorkspaceGate>{() => <HealthList />}</WorkspaceGate>
    </div>
  );
}

function HealthList() {
  const allowed = useCan()("reveal_secrets");
  const query = useSecretHealth(allowed);
  const [only, setOnly] = useState<Problem | null>(null);
  const [vaultId, setVaultId] = useState("");
  const [shown, setShown] = useState(PAGE);

  if (!allowed) {
    return (
      <div className="mt-6">
        <EmptyState
          icon={HeartPulse}
          title="Your role can't check values"
          description="Members, admins and the owner can."
        />
      </div>
    );
  }
  if (query.isPending) {
    return <Loading className="border-border bg-card mt-6 h-40 rounded-xl border" />;
  }
  if (query.isLoadingError) {
    return (
      <div className="mt-6">
        <LoadError what="the check" onRetry={() => void query.refetch()} />
      </div>
    );
  }
  const { secrets: all, checked, total } = query.data;
  const vaults = [...new Map(all.map((s) => [s.vaultId, s.vaultName]))].sort((a, b) =>
    a[1].localeCompare(b[1]),
  );
  // One whose last problem was settled since it was picked shows every vault again.
  const inVault = vaults.some(([id]) => id === vaultId) ? vaultId : "";
  const secrets = inVault ? all.filter((s) => s.vaultId === inVault) : all;
  const counts = PROBLEMS.map((p) => ({ ...p, n: secrets.filter(p.has).length }));
  // A kind that has emptied since it was picked shows everything again.
  const picked = counts.find((p) => p.value === only && p.n > 0);
  const rows = picked ? secrets.filter(picked.has) : secrets;
  const labels = new Map(all.map((s) => [s.id, s.label]));

  return (
    <div className="mt-7 space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
        <p className="text-muted-foreground text-sm" role="status">
          {checked} secret{checked === 1 ? "" : "s"} checked{" "}
          <When at={new Date(query.dataUpdatedAt).toISOString()} />
          {total > checked && `, of ${total}, the longest unchanged first`}.
        </p>
        <button
          type="button"
          className={buttonStyles.outline}
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          <RotateCw size={17} strokeWidth={1.75} aria-hidden="true" />
          {query.isFetching ? "Checking…" : "Check again"}
        </button>
      </div>
      {all.length === 0 ? (
        <EmptyState
          icon={HeartPulse}
          title={total === 0 ? "Nothing to check yet" : "Nothing needs changing"}
          description="No value is overdue, reused, weak or over a year old. Set how often a secret should change when you edit it."
        />
      ) : (
        <>
          <div role="group" aria-label="Which" className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {counts.map((p) => {
              const on = picked?.value === p.value;
              return (
                <button
                  key={p.value}
                  type="button"
                  aria-pressed={on}
                  disabled={p.n === 0}
                  className={`rounded-xl border px-5 py-4 text-left transition-colors ${
                    on
                      ? "border-brand bg-brand-wash"
                      : "bg-card border-border enabled:hover:bg-muted"
                  }`}
                  onClick={() => setOnly(on ? null : p.value)}
                >
                  <span className="text-foreground block text-3xl leading-tight font-semibold tracking-[-0.02em] tabular-nums">
                    {p.n}
                  </span>{" "}
                  <span className="text-muted-foreground block text-sm">{p.label}</span>
                </button>
              );
            })}
          </div>
          {vaults.length > 1 && (
            <select
              aria-label="Vault"
              value={inVault}
              onChange={(event) => setVaultId(event.target.value)}
              className={`${fieldStyles} max-w-xs`}
            >
              <option value="">Every vault</option>
              {vaults.map(([id, name]) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
            </select>
          )}
          <ul
            aria-label="Secrets worth changing"
            className="divide-border border-border divide-y border-t"
          >
            {rows.slice(0, shown).map((s) => (
              <li key={s.id} className="flex flex-wrap items-center gap-x-6 gap-y-1.5 py-3.5">
                <div className="min-w-0 flex-1 basis-56">
                  <Link
                    href={`/vaults/${s.vaultId}/secrets/${s.id}`}
                    className="text-foreground block text-base font-semibold break-words"
                  >
                    {s.label}
                  </Link>
                  <p className="text-muted-foreground mt-0.5 text-sm">
                    {secretTypeSpec(s.type).label} in {s.vaultName} · last changed{" "}
                    {formatDate(s.rotatedAt)}
                  </p>
                </div>
                <ul className="text-warning space-y-0.5 text-sm sm:text-right">
                  {problemsOf(s, labels).map((p) => (
                    <li key={p}>{p}</li>
                  ))}
                </ul>
                <Link
                  href={`/vaults/${s.vaultId}/secrets/${s.id}/edit`}
                  aria-label={`Change it: ${s.label}`}
                  className={buttonStyles.outline}
                >
                  Change it
                </Link>
              </li>
            ))}
          </ul>
          {rows.length > shown && (
            <div className="flex justify-center">
              <button
                type="button"
                className={buttonStyles.ghost}
                onClick={() => setShown(shown + PAGE)}
              >
                Show more
              </button>
            </div>
          )}
        </>
      )}
    </div>
  );
}

/** What's wrong with one, in words. */
function problemsOf(s: SecretHealth, labels: Map<string, string>): string[] {
  const out: string[] = [];
  if (s.overdue && s.rotationDueAt) out.push(`Was due to change ${relativeDays(s.rotationDueAt)}`);
  if (s.weak) out.push("Short or easy to guess");
  if (s.reusedCount === 1) {
    out.push(`Same value as ${labels.get(s.reusedIn[0] ?? "") ?? "another secret"}`);
  } else if (s.reusedCount > 1) {
    out.push(`Same value as ${s.reusedCount} others`);
  }
  if (s.old) out.push("Over a year old");
  return out;
}
