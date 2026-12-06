"use client";

import { useState } from "react";
import { Eye, History, RotateCcw, Tag } from "lucide-react";
import {
  ConfirmDialog,
  LoadError,
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/format";
import {
  useLabelVersion,
  useRestoreVersion,
  useRevealVersion,
  useSecretVersions,
} from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import { useCan } from "@/lib/workspace/permissions";
import { VERSION_LABEL_MAX, type Secret, type SecretVersion, type Vault } from "@/types";
import { OpenedSheet } from "./opened-sheet";

/**
 * VersionHistory - every version of a secret, newest first
 *
 * A ledger of number, label, date and author, with the current version
 * marked. Any version can be opened (decrypted) without restoring it, given a
 * label, or restored - which appends a copy as a new version and never
 * rewrites history.
 */
export function VersionHistory({ vault, secret }: { vault: Vault; secret: Secret }) {
  // Viewing a version means opening its values; labels and restores edit
  // the secret (ADR-042).
  const allowed = useCan();
  const { data: versions, isPending, isError, refetch } = useSecretVersions(vault.id, secret.id);
  const [viewing, setViewing] = useState<SecretVersion | null>(null);
  const [labeling, setLabeling] = useState<SecretVersion | null>(null);
  const [restoring, setRestoring] = useState<SecretVersion | null>(null);
  const restore = useRestoreVersion(vault.id, secret.id);
  const trashed = secret.status === "trashed";

  const onRestore = async () => {
    if (!restoring) return;
    const result = await restore.mutateAsync(restoring.id);
    toast.success(
      `Version ${restoring.versionNumber} restored`,
      `Its values are now version ${result.newVersionNumber}.`,
    );
  };

  return (
    <section aria-labelledby="history-heading" className="mt-10">
      <h2 id="history-heading" className={`${labelStyles} mb-3 flex items-center gap-2`}>
        <History size={13} strokeWidth={1.75} aria-hidden="true" />
        Version history
      </h2>
      {isPending ? (
        <div className="border-env-line h-24 animate-pulse rounded-sm border" aria-busy="true" />
      ) : isError ? (
        <LoadError what="the version history" onRetry={() => void refetch()} />
      ) : (
        <ol className="border-env-line divide-env-line-soft divide-y rounded-sm border">
          {versions.map((v) => (
            <li
              key={v.id}
              aria-label={`Version ${v.versionNumber}`}
              aria-current={v.isCurrent ? "true" : undefined}
              className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 sm:px-5"
            >
              <span className="env-num text-env-cream w-10 shrink-0 text-[13px] font-semibold tabular-nums">
                v{v.versionNumber}
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  {v.versionLabel ? (
                    <span className="env-num text-env-cream-strong text-[12.5px]">
                      {v.versionLabel}
                    </span>
                  ) : (
                    <span className="text-env-cream-dim text-[12.5px]">No label</span>
                  )}
                  {v.isCurrent && (
                    <span className="env-num border-env-indigo-line text-env-indigo-bright rounded-sm border px-1.5 py-0.5 text-[10px] tracking-[0.14em] uppercase">
                      current
                    </span>
                  )}
                </div>
                <p className="env-num text-env-cream-dim mt-0.5 text-[11.5px]">
                  {formatDateTime(v.createdAt)}
                  {v.createdByEmail && <> · {v.createdByEmail}</>}
                </p>
              </div>
              <div className="flex shrink-0 gap-1">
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
                {allowed("edit_secrets") && (
                  <button
                    type="button"
                    className={buttonStyles.ghost}
                    onClick={() => setLabeling(v)}
                    aria-label={`Label version ${v.versionNumber}`}
                  >
                    <Tag size={14} strokeWidth={1.75} aria-hidden="true" />
                    Label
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
      {labeling && (
        <LabelVersionDialog
          vaultId={vault.id}
          secretId={secret.id}
          version={labeling}
          onClose={() => setLabeling(null)}
        />
      )}
      <ConfirmDialog
        open={!!restoring}
        onOpenChange={(open) => !open && setRestoring(null)}
        title={`Restore version ${restoring?.versionNumber ?? ""}?`}
        description="Its values become a new current version. Every existing version stays in the history."
        confirmLabel="Restore version"
        onConfirm={onRestore}
      />
    </section>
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
  const [values, setValues] = useState<Record<string, string> | null>(null);

  const open = async () => {
    try {
      const revealed = await reveal.mutateAsync(version.id);
      setValues(revealed.fields ?? {});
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
          values={values}
          note="opened · closes with this dialog"
        />
      ) : (
        <div className="env-hatch border-env-line flex flex-col items-center gap-4 rounded-sm border px-6 py-10">
          <p className="text-env-cream-mid text-[14px]">This version&apos;s values are sealed.</p>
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

function LabelVersionDialog({
  vaultId,
  secretId,
  version,
  onClose,
}: {
  vaultId: string;
  secretId: string;
  version: SecretVersion;
  onClose: () => void;
}) {
  const label = useLabelVersion(vaultId, secretId);
  const [value, setValue] = useState(version.versionLabel ?? "");
  const [error, setError] = useState<string | null>(null);

  const save = async () => {
    setError(null);
    try {
      await label.mutateAsync({ versionId: version.id, label: value.trim() });
      toast.success(value.trim() ? "Version labeled" : "Label cleared");
      onClose();
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open
      onOpenChange={(next) => !next && !label.isPending && onClose()}
      title={`Label version ${version.versionNumber}`}
      description="A short name for this version, like “pre-rotation”. Leave it empty to clear it."
      width="sm"
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <label htmlFor="version-label" className={labelStyles}>
          Label
        </label>
        <input
          id="version-label"
          autoFocus
          autoComplete="off"
          maxLength={VERSION_LABEL_MAX}
          value={value}
          onChange={(event) => setValue(event.target.value)}
          disabled={label.isPending}
          className={`${fieldStyles} mt-2`}
          placeholder="pre-rotation"
        />
        {error && (
          <p role="alert" className={fieldErrorStyles}>
            {error}
          </p>
        )}
        <div className="mt-6 flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={onClose}
            disabled={label.isPending}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary} disabled={label.isPending}>
            {label.isPending ? "Saving…" : "Save label"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
