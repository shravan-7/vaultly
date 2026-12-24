"use client";

import { useDeferredValue, useEffect, useRef, useState } from "react";
import { Eye, GitCompare, History, RotateCcw } from "lucide-react";
import {
  ConfirmDialog,
  LoadError,
  Modal,
  buttonStyles,
  fieldStyles,
  labelStyles,
  toast,
  Mark,
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/format";
import {
  useCompareVersions,
  useLabelVersion,
  useRestorePreview,
  useRestoreVersion,
  useRevealVersion,
  useSecretVersions,
} from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import { shownEmail } from "@/lib/service-accounts/identity";
import { useCan } from "@/lib/workspace/permissions";
import {
  VERSION_LABEL_MAX,
  type FieldStatus,
  type Secret,
  type SecretVersion,
  type VersionComparison,
  type Vault,
} from "@/types";
import { OpenedSheet, type OpenedValues } from "./opened-sheet";
import { Loading } from "@/components/app/loading";

/** Fewer versions than this fit on the screen, and need no search. */
const SEARCH_FROM = 5;

const NO_VERSION_FILTER = { q: "", from: "", to: "" };

/** A field's display name for a secret's type ("Private key", not "privateKey"). */
function fieldLabel(secret: Secret, name: string, custom = false): string {
  if (custom) return name; // a custom field is called what its author called it
  return secretTypeSpec(secret.type).fields.find((f) => f.name === name)?.label ?? name;
}

const STATUS_STYLE: Record<FieldStatus, string> = {
  added: "border-sage-line text-sage",
  removed: "border-error text-error",
  changed: "border-amber-500/60 text-foreground bg-amber-500/10",
  unchanged: "border-border text-faint",
};

/**
 * VersionHistory - every version of a secret, as a timeline, newest first
 *
 * Number, label, date and author, the current version marked and restores
 * marked "restored from v3". Any version can be opened (decrypted) without
 * restoring it, labeled in place, compared with another, or restored - which
 * appends a copy as a new version and never rewrites history. The history can
 * be searched by label and date.
 */
export function VersionHistory({ vault, secret }: { vault: Vault; secret: Secret }) {
  // Viewing or comparing versions means opening their values; labels and
  // restores edit the secret (ADR-042).
  const allowed = useCan();
  const [filter, setFilter] = useState(NO_VERSION_FILTER);
  const deferredQ = useDeferredValue(filter.q);
  const {
    data: versions,
    isPending,
    isLoadingError,
    refetch,
  } = useSecretVersions(vault.id, secret.id, { ...filter, q: deferredQ });
  const [viewing, setViewing] = useState<SecretVersion | null>(null);
  const [restoring, setRestoring] = useState<SecretVersion | null>(null);
  const [selected, setSelected] = useState<string[]>([]);
  const [comparing, setComparing] = useState<[SecretVersion, SecretVersion] | null>(null);
  const restore = useRestoreVersion(vault.id, secret.id);
  const trashed = secret.status === "trashed";
  const filtered = filter.q !== "" || filter.from !== "" || filter.to !== "";

  // Two are needed to compare, and a handful to need a search.
  const comparable = allowed("reveal_secrets") && secret.currentVersionNumber > 1;
  const searchable = secret.currentVersionNumber > SEARCH_FROM;

  const onRestore = async () => {
    if (!restoring) return;
    const result = await restore.mutateAsync(restoring.id);
    toast.success(
      `Version ${restoring.versionNumber} restored`,
      `Its values are now version ${result.newVersionNumber}.`,
    );
  };

  const toggleSelected = (id: string) =>
    setSelected((prev) => {
      // A filter can hide a ticked version: only the shown ones count.
      const visible = prev.filter((x) => (versions ?? []).some((v) => v.id === x));
      if (visible.includes(id)) return visible.filter((x) => x !== id);
      return visible.length >= 2 ? [visible[1] ?? id, id] : [...visible, id];
    });
  // Only versions still shown count: a filter can hide a ticked one.
  const picked = (versions ?? []).filter((v) => selected.includes(v.id));

  return (
    <section aria-labelledby="history-heading">
      <h2 id="history-heading" className={`${labelStyles} mb-3 flex items-center gap-2`}>
        <History size={13} strokeWidth={1.75} aria-hidden="true" />
        Version history
      </h2>

      {(searchable || comparable) && (
        <div className="mb-3 flex flex-wrap items-end justify-end gap-3">
          {searchable && (
            <div
              role="search"
              aria-label="Find versions"
              className="flex min-w-0 flex-1 flex-wrap items-end gap-3"
            >
              <div className="min-w-44 flex-1">
                <label htmlFor="version-q" className={labelStyles}>
                  Label
                </label>
                <input
                  id="version-q"
                  type="search"
                  autoComplete="off"
                  placeholder="pre-rotation"
                  value={filter.q}
                  onChange={(e) => setFilter({ ...filter, q: e.target.value })}
                  className={`${fieldStyles} mt-1.5`}
                />
              </div>
              <div>
                <label htmlFor="version-from" className={labelStyles}>
                  From
                </label>
                <input
                  id="version-from"
                  type="date"
                  value={filter.from}
                  max={filter.to || undefined}
                  onChange={(e) => setFilter({ ...filter, from: e.target.value })}
                  className={`${fieldStyles} mt-1.5`}
                />
              </div>
              <div>
                <label htmlFor="version-to" className={labelStyles}>
                  To
                </label>
                <input
                  id="version-to"
                  type="date"
                  value={filter.to}
                  min={filter.from || undefined}
                  onChange={(e) => setFilter({ ...filter, to: e.target.value })}
                  className={`${fieldStyles} mt-1.5`}
                />
              </div>
              {filtered && (
                <button
                  type="button"
                  className={buttonStyles.ghost}
                  onClick={() => setFilter(NO_VERSION_FILTER)}
                >
                  Clear
                </button>
              )}
            </div>
          )}
          {comparable && (
            <button
              type="button"
              className={buttonStyles.outline}
              disabled={picked.length !== 2}
              onClick={() => {
                const [a, b] = [...picked].sort((x, y) => x.versionNumber - y.versionNumber);
                if (a && b) setComparing([a, b]);
              }}
            >
              <GitCompare size={14} strokeWidth={1.75} aria-hidden="true" />
              {picked.length === 2
                ? `Compare v${Math.min(...picked.map((p) => p.versionNumber))} and v${Math.max(...picked.map((p) => p.versionNumber))}`
                : "Compare (pick two)"}
            </button>
          )}
        </div>
      )}

      {isPending ? (
        <Loading className="border-border bg-card h-24 rounded-xl border" />
      ) : isLoadingError ? (
        <LoadError what="the version history" onRetry={() => void refetch()} />
      ) : versions.length === 0 ? (
        <p className="text-muted-foreground border-border bg-card rounded-xl border px-5 py-4 text-[13.5px]">
          No versions match.
        </p>
      ) : (
        <ol className="border-border bg-card divide-border-subtle divide-y rounded-xl border">
          {versions.map((v) => (
            <li
              key={v.id}
              aria-label={`Version ${v.versionNumber}`}
              aria-current={v.isCurrent ? "true" : undefined}
              className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 sm:px-5"
            >
              {comparable && (
                <input
                  type="checkbox"
                  aria-label={`Select version ${v.versionNumber} to compare`}
                  checked={selected.includes(v.id)}
                  onChange={() => toggleSelected(v.id)}
                />
              )}
              <span
                aria-hidden="true"
                className={`size-2 shrink-0 rounded-full ${v.isCurrent ? "bg-sage" : "bg-faint"}`}
              />
              <span className="text-foreground w-10 shrink-0 font-mono text-[13px] font-semibold tabular-nums">
                v{v.versionNumber}
              </span>
              <div className="min-w-0 flex-1 basis-48">
                <div className="flex flex-wrap items-center gap-2">
                  <InlineLabel
                    vaultId={vault.id}
                    secretId={secret.id}
                    version={v}
                    canEdit={allowed("edit_secrets")}
                  />
                  {v.isCurrent && <Mark tone="sage">current</Mark>}
                  {v.restoredFromVersionNumber !== null && (
                    <span className="text-muted-foreground font-mono text-[13px] tabular-nums">
                      restored from v{v.restoredFromVersionNumber}
                    </span>
                  )}
                </div>
                <p className="text-muted-foreground mt-0.5 text-[13px] break-words">
                  {formatDateTime(v.createdAt)}
                  {v.createdByEmail && <> · {shownEmail(v.createdByEmail)}</>}
                </p>
              </div>
              <div className="ml-auto flex shrink-0 gap-1">
                {allowed("reveal_secrets") && (
                  <button
                    type="button"
                    className={buttonStyles.ghost}
                    onClick={() => setViewing(v)}
                    aria-label={`View version ${v.versionNumber}`}
                  >
                    <Eye size={14} strokeWidth={1.75} aria-hidden="true" />
                    View
                  </button>
                )}
                {!v.isCurrent && !trashed && allowed("edit_secrets") && (
                  <button
                    type="button"
                    className={buttonStyles.ghost}
                    onClick={() => setRestoring(v)}
                    aria-label={`Restore version ${v.versionNumber}`}
                  >
                    <RotateCcw size={14} strokeWidth={1.75} aria-hidden="true" />
                    Restore
                  </button>
                )}
              </div>
            </li>
          ))}
        </ol>
      )}

      {viewing && (
        <ViewVersionDialog
          vaultId={vault.id}
          secret={secret}
          version={viewing}
          onClose={() => setViewing(null)}
        />
      )}
      {comparing && (
        <CompareDialog
          vaultId={vault.id}
          secret={secret}
          from={comparing[0]}
          to={comparing[1]}
          onClose={() => setComparing(null)}
        />
      )}
      <ConfirmDialog
        open={!!restoring}
        onOpenChange={(open) => !open && setRestoring(null)}
        title={`Restore version ${restoring?.versionNumber ?? ""}?`}
        description={
          restoring && (
            <RestorePreviewList vaultId={vault.id} secret={secret} versionId={restoring.id} />
          )
        }
        confirmLabel="Restore version"
        onConfirm={onRestore}
      />
    </section>
  );
}

/** What a restore would change, before it's confirmed: field names only. */
function RestorePreviewList({
  vaultId,
  secret,
  versionId,
}: {
  vaultId: string;
  secret: Secret;
  versionId: string;
}) {
  const { data, isPending, isLoadingError } = useRestorePreview(vaultId, secret.id, versionId);
  return (
    <span className="block space-y-2">
      <span className="block">
        Its values become a new current version. Every existing version stays in the history.
      </span>
      {isPending ? (
        <span className="block" aria-busy="true">
          Checking what would change…
        </span>
      ) : isLoadingError ? (
        <span className="block">Couldn&apos;t check what would change.</span>
      ) : data.changes.length === 0 ? (
        <span className="block">Nothing would change: its values match the current ones.</span>
      ) : (
        <span className="block">
          <span className="block">These fields would change:</span>
          <ul aria-label="Fields that would change" className="mt-1 space-y-1">
            {data.changes.map((c) => (
              <li
                key={`${c.custom ? "custom" : "field"}:${c.name}`}
                className="flex items-center gap-2"
              >
                <span className="text-foreground font-mono tabular-nums">
                  {fieldLabel(secret, c.name, c.custom)}
                </span>
                {c.custom && <CustomMark />}
                <span className={`rounded-sm border px-1.5 text-[12px] ${STATUS_STYLE[c.status]}`}>
                  {c.status}
                </span>
              </li>
            ))}
          </ul>
        </span>
      )}
    </span>
  );
}

/** A version's label, edited in place: click, type, Enter to save, Esc to cancel. */
function InlineLabel({
  vaultId,
  secretId,
  version,
  canEdit,
}: {
  vaultId: string;
  secretId: string;
  version: SecretVersion;
  canEdit: boolean;
}) {
  const label = useLabelVersion(vaultId, secretId);
  const [editing, setEditing] = useState(false);
  const settled = useRef(false);
  const [value, setValue] = useState(version.versionLabel ?? "");

  const text = version.versionLabel ? (
    <span className="text-foreground font-mono text-[13px] tabular-nums">
      {version.versionLabel}
    </span>
  ) : (
    <span className="text-faint text-[13px]">{canEdit ? "Add label" : "No label"}</span>
  );
  if (!editing) {
    if (!canEdit) return text;
    return (
      <button
        type="button"
        aria-label={`${version.versionLabel || "Add label"}, edit label of version ${version.versionNumber}`}
        className="hover:bg-muted -mx-1 rounded-sm px-1 text-left"
        onClick={() => {
          setValue(version.versionLabel ?? "");
          settled.current = false;
          setEditing(true);
        }}
      >
        {text}
      </button>
    );
  }

  const save = async () => {
    // Enter, Escape and the blur that closing the input causes all end here:
    // only the first one counts.
    if (settled.current) return;
    settled.current = true;
    setEditing(false);
    const next = value.trim();
    if (next === (version.versionLabel ?? "")) return;
    try {
      await label.mutateAsync({ versionId: version.id, label: next });
      toast.success(next ? "Version labeled" : "Label cleared");
    } catch (err) {
      toast.error("Couldn't save the label", getErrorMessage(err));
    }
  };
  return (
    <input
      autoFocus
      aria-label={`Label of version ${version.versionNumber}`}
      autoComplete="off"
      maxLength={VERSION_LABEL_MAX}
      value={value}
      placeholder="pre-rotation"
      onChange={(e) => setValue(e.target.value)}
      onBlur={() => void save()}
      onKeyDown={(e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          void save();
        } else if (e.key === "Escape") {
          e.preventDefault();
          settled.current = true;
          setEditing(false);
        }
      }}
      className={`${fieldStyles} h-7 w-48! py-0! text-[13px]`}
    />
  );
}

/**
 * CompareDialog - two versions side by side, changes highlighted
 *
 * Opens masked: which fields changed, not their values. "Reveal values" asks
 * for them (audited like any comparison); they go when the dialog closes.
 */
function CompareDialog({
  vaultId,
  secret,
  from,
  to,
  onClose,
}: {
  vaultId: string;
  secret: Secret;
  from: SecretVersion;
  to: SecretVersion;
  onClose: () => void;
}) {
  const compare = useCompareVersions(vaultId, secret.id);
  const [result, setResult] = useState<VersionComparison | null>(null);
  const [error, setError] = useState<string | null>(null);
  const { mutateAsync } = compare;

  // Open masked, once.
  useEffect(() => {
    let live = true;
    mutateAsync({ from: from.id, to: to.id, reveal: false })
      .then((r) => live && setResult(r))
      .catch((err: unknown) => live && setError(getErrorMessage(err)));
    return () => {
      live = false;
    };
  }, [mutateAsync, from.id, to.id]);

  const reveal = async () => {
    try {
      setResult(await mutateAsync({ from: from.id, to: to.id, reveal: true }));
    } catch (err) {
      toast.error("Couldn't reveal the values", getErrorMessage(err));
    }
  };

  return (
    <Modal
      open
      onOpenChange={(next) => !next && onClose()}
      title={`Compare v${from.versionNumber} and v${to.versionNumber}`}
      description="Changed fields are highlighted. Values stay masked until you reveal them."
      width="lg"
    >
      {error ? (
        <p role="alert" className="text-error text-[13px]">
          {error}
        </p>
      ) : !result ? (
        <Loading className="border-border bg-card h-24 rounded-xl border" />
      ) : (
        <div className="space-y-4">
          <table
            className="w-full border-collapse text-left text-[13px]"
            aria-label="Field changes"
          >
            <thead>
              <tr className="microcap">
                <th className="py-2 pr-3 font-normal">Field</th>
                <th className="py-2 pr-3 font-normal">v{from.versionNumber}</th>
                <th className="py-2 pr-3 font-normal">v{to.versionNumber}</th>
                <th className="py-2 font-normal">Change</th>
              </tr>
            </thead>
            <tbody className="divide-border-subtle divide-y">
              {result.fields.map((f) => (
                <tr
                  key={`${f.custom ? "custom" : "field"}:${f.name}`}
                  className={f.status === "unchanged" ? "" : "bg-amber-500/5"}
                >
                  <td className="py-2 pr-3 align-top break-words">
                    {fieldLabel(secret, f.name, f.custom)}
                    {f.custom && (
                      <span className="ml-2">
                        <CustomMark hidden={f.hidden} />
                      </span>
                    )}
                  </td>
                  <Cell value={f.from} revealed={result.revealed} present={f.status !== "added"} />
                  <Cell value={f.to} revealed={result.revealed} present={f.status !== "removed"} />
                  <td className="py-2 align-top">
                    <span
                      className={`rounded-sm border px-1.5 text-[12px] ${STATUS_STYLE[f.status]}`}
                    >
                      {f.status}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {result.fields.every((f) => f.status === "unchanged") && (
            <p className="text-muted-foreground text-[13px]">
              These versions hold the same values.
            </p>
          )}
          {!result.revealed && (
            <div className="flex justify-end">
              <button
                type="button"
                className={buttonStyles.outline}
                onClick={() => void reveal()}
                disabled={compare.isPending}
              >
                <Eye size={14} strokeWidth={1.75} aria-hidden="true" />
                Reveal values
              </button>
            </div>
          )}
        </div>
      )}
    </Modal>
  );
}

/** Marks a custom field (Slice 9.2) among the type's own. */
function CustomMark({ hidden = false }: { hidden?: boolean }) {
  return (
    <span className="text-faint font-mono text-[13px] tracking-normal normal-case">
      {hidden ? "custom · hidden" : "custom"}
    </span>
  );
}

function Cell({
  value,
  revealed,
  present,
}: {
  value: string | null;
  revealed: boolean;
  present: boolean;
}) {
  return (
    <td className="py-2 pr-3 align-top font-mono break-all tabular-nums">
      {!present ? (
        <span className="text-faint">—</span>
      ) : revealed ? (
        <span className="text-foreground">{value}</span>
      ) : (
        <span className="text-faint" aria-label="masked">
          ••••••
        </span>
      )}
    </td>
  );
}

/** Decrypts one old version into a modal; nothing about the secret changes. */
function ViewVersionDialog({
  vaultId,
  secret,
  version,
  onClose,
}: {
  vaultId: string;
  secret: Secret;
  version: SecretVersion;
  onClose: () => void;
}) {
  const reveal = useRevealVersion(vaultId, secret.id);
  const [values, setValues] = useState<OpenedValues | null>(null);

  const open = async () => {
    try {
      const revealed = await reveal.mutateAsync(version.id);
      setValues({ fields: revealed.fields ?? {}, customFields: revealed.customFields ?? [] });
    } catch (err) {
      toast.error("Couldn't open this version", getErrorMessage(err));
    }
  };

  return (
    <Modal
      open
      onOpenChange={(next) => !next && onClose()}
      title={`Version ${version.versionNumber}${version.versionLabel ? ` · ${version.versionLabel}` : ""}`}
      description={`Saved ${formatDateTime(version.createdAt)}. Viewing doesn't restore it.`}
      width="lg"
    >
      {values ? (
        <OpenedSheet
          spec={secretTypeSpec(secret.type)}
          values={values.fields}
          customFields={values.customFields}
          note="Hidden again when this closes."
        />
      ) : (
        <div className="border-border bg-card flex flex-col items-center gap-4 rounded-xl border px-6 py-10">
          <p className="text-muted-foreground text-[14px]">
            This version&apos;s values are hidden.
          </p>
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => void open()}
            disabled={reveal.isPending}
          >
            <Eye size={14} strokeWidth={1.75} aria-hidden="true" />
            {reveal.isPending ? "Decrypting…" : "Reveal this version"}
          </button>
        </div>
      )}
    </Modal>
  );
}
