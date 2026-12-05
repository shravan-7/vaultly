"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  ArrowLeft,
  Check,
  Copy,
  Eye,
  EyeOff,
  KeyRound,
  Pencil,
  RotateCcw,
  Trash2,
} from "lucide-react";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  PageHeader,
  buttonStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { VaultLoader } from "@/components/vaults/vault-loader";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/format";
import { useRestoreSecret, useRevealSecret, useSecret, useTrashSecret } from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import type { Secret, Vault } from "@/types";
import { EnvBadge, StatusBadge, TagChip } from "./badges";

/** Revealed values re-seal on their own after this long. */
const RESEAL_AFTER_MS = 60_000;

/**
 * SecretDetail - one secret: metadata always, values only when opened
 *
 * Values stay sealed (masked) until Reveal decrypts them on the server.
 * Opened, they sit on the cream sheet (the design's "opened" material), can
 * be copied field by field, and re-seal after a minute or on demand. They
 * live only in this component's state, never in the query cache.
 */
export function SecretDetail({ vaultId, secretId }: { vaultId: string; secretId: string }) {
  return (
    <div className="mx-auto max-w-4xl">
      <VaultLoader vaultId={vaultId}>
        {(vault) => <SecretBody vault={vault} secretId={secretId} />}
      </VaultLoader>
    </div>
  );
}

function SecretBody({ vault, secretId }: { vault: Vault; secretId: string }) {
  const { data: secret, isPending, isError, error, refetch } = useSecret(vault.id, secretId);

  const back = (
    <Link
      href={`/vaults/${vault.id}`}
      className="env-no-theme text-env-cream-mid hover:text-env-cream mb-6 inline-flex items-center gap-1.5 text-[13px] transition-colors"
    >
      <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
      {vault.name}
    </Link>
  );

  if (isPending) {
    return (
      <>
        {back}
        <div className="bg-env-cream-faint h-40 animate-pulse rounded-sm" aria-busy="true" />
      </>
    );
  }
  if (isError) {
    return (
      <>
        {back}
        {getErrorCode(error) === "not_found" ? (
          <EmptyState
            icon={KeyRound}
            title="Secret not found"
            description="It isn't in this vault. It may have been moved or the link is wrong."
          />
        ) : (
          <LoadError what="this secret" onRetry={() => void refetch()} />
        )}
      </>
    );
  }
  return (
    <>
      {back}
      {/* Keyed so a new version or restore starts sealed again. */}
      <SecretView
        key={`${secret.id}:${secret.currentVersionNumber}:${secret.status}`}
        vault={vault}
        secret={secret}
      />
    </>
  );
}

function SecretView({ vault, secret }: { vault: Vault; secret: Secret }) {
  const router = useRouter();
  const spec = secretTypeSpec(secret.type);
  const reveal = useRevealSecret(vault.id, secret.id);
  const trash = useTrashSecret(vault.id, secret.id);
  const restore = useRestoreSecret(vault.id, secret.id);
  const [values, setValues] = useState<Record<string, string> | null>(null);
  const [confirmTrash, setConfirmTrash] = useState(false);
  const trashed = secret.status === "trashed";

  // Re-seal on a timer, and always on the way out.
  useEffect(() => {
    if (!values) return;
    const timer = setTimeout(() => setValues(null), RESEAL_AFTER_MS);
    return () => clearTimeout(timer);
  }, [values]);

  const open = async () => {
    try {
      const revealed = await reveal.mutateAsync();
      setValues(revealed.fields ?? {});
    } catch (err) {
      toast.error("Couldn't reveal the secret", getErrorMessage(err));
    }
  };

  const onTrash = async () => {
    await trash.mutateAsync();
    toast.success("Moved to trash", `${secret.label} can be restored from the trash.`);
    router.push(`/vaults/${vault.id}`);
  };

  const onRestore = async () => {
    try {
      await restore.mutateAsync();
      toast.success("Secret restored");
    } catch (err) {
      toast.error("Couldn't restore the secret", getErrorMessage(err));
    }
  };

  return (
    <>
      <PageHeader
        title={secret.label}
        description={secret.description || undefined}
        actions={
          trashed ? (
            <button
              type="button"
              className={buttonStyles.primary}
              onClick={() => void onRestore()}
              disabled={restore.isPending}
            >
              <RotateCcw size={14} strokeWidth={1.75} aria-hidden="true" />
              Restore
            </button>
          ) : (
            <>
              <Link
                href={`/vaults/${vault.id}/secrets/${secret.id}/edit`}
                className={`${buttonStyles.outline} env-no-theme`}
              >
                <Pencil size={14} strokeWidth={1.75} aria-hidden="true" />
                Edit
              </Link>
              <button
                type="button"
                className={buttonStyles.ghost}
                onClick={() => setConfirmTrash(true)}
              >
                <Trash2 size={14} strokeWidth={1.75} aria-hidden="true" />
                Delete
              </button>
            </>
          )
        }
      />

      {trashed && (
        <p
          role="status"
          className="border-env-cream-dim text-env-cream-strong mt-6 rounded-sm border border-dashed px-4 py-3 text-[13.5px]"
        >
          This secret is in the trash. Restore it to edit it again.
        </p>
      )}

      <dl className="env-num text-env-cream-mid mt-5 flex flex-wrap items-center gap-x-6 gap-y-2.5 text-[12px]">
        <div className="flex items-center gap-2">
          <dt className="sr-only">Type</dt>
          <dd className="text-env-cream-strong">{spec.label}</dd>
        </div>
        <div className="flex items-center gap-2">
          <dt className="sr-only">Environment</dt>
          <dd>
            <EnvBadge env={secret.environmentTag} />
          </dd>
        </div>
        <StatusBadge status={secret.status} />
        <div className="flex gap-1.5">
          <dt>version</dt>
          <dd className="text-env-cream-strong tabular-nums">{secret.currentVersionNumber}</dd>
        </div>
        <div className="flex gap-1.5">
          <dt>updated</dt>
          <dd className="text-env-cream-strong">{formatDateTime(secret.updatedAt)}</dd>
        </div>
      </dl>
      {secret.tags.length > 0 && (
        <div className="mt-3 flex flex-wrap gap-1.5" aria-label="Tags">
          {secret.tags.map((tag) => (
            <TagChip key={tag} tag={tag} />
          ))}
        </div>
      )}

      <section aria-labelledby="values-heading" className="mt-8">
        <div className="mb-3 flex items-center justify-between gap-4">
          <h2 id="values-heading" className={labelStyles}>
            Values {values ? "· opened" : "· sealed"}
          </h2>
          {values ? (
            <button type="button" className={buttonStyles.ghost} onClick={() => setValues(null)}>
              <EyeOff size={14} strokeWidth={1.75} aria-hidden="true" />
              Hide
            </button>
          ) : (
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={() => void open()}
              disabled={reveal.isPending}
            >
              <Eye size={14} strokeWidth={1.75} aria-hidden="true" />
              {reveal.isPending ? "Decrypting…" : "Reveal"}
            </button>
          )}
        </div>

        {values ? (
          <div className="env-cream-field env-shadow-paper env-reveal rounded-sm p-1.5">
            <dl className="border-env-cream-line divide-env-cream-line divide-y rounded-sm border">
              {spec.fields.map((field) => (
                <OpenedValue
                  key={field.name}
                  label={field.label}
                  value={values[field.name] ?? ""}
                  multiline={!!field.multiline}
                />
              ))}
            </dl>
            <p className="env-num text-env-ink-mid px-3 pt-2 pb-1 text-[11px]">
              opened · re-seals in a minute
            </p>
          </div>
        ) : (
          <dl className="env-hatch border-env-line divide-env-line-soft divide-y rounded-sm border">
            {spec.fields.map((field) => (
              <div
                key={field.name}
                className="grid gap-1 px-4 py-3 sm:grid-cols-[160px_minmax(0,1fr)] sm:gap-4"
              >
                <dt className="env-label text-[10px] sm:pt-0.5">{field.label}</dt>
                <dd
                  className="env-num text-env-cream-dim text-[13px] tracking-[0.2em]"
                  aria-label="hidden"
                >
                  ••••••••••••
                </dd>
              </div>
            ))}
          </dl>
        )}
      </section>

      <ConfirmDialog
        open={confirmTrash}
        onOpenChange={setConfirmTrash}
        title={`Move ${secret.label} to the trash?`}
        description="It stops showing in the vault. You can restore it from the trash."
        confirmLabel="Move to trash"
        onConfirm={onTrash}
      />
    </>
  );
}

function OpenedValue({
  label,
  value,
  multiline,
}: {
  label: string;
  value: string;
  multiline: boolean;
}) {
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      toast.error("Couldn't copy", "Your browser blocked clipboard access.");
    }
  };

  return (
    <div className="grid gap-1 px-4 py-3 sm:grid-cols-[160px_minmax(0,1fr)_auto] sm:items-start sm:gap-4">
      <dt className="env-label text-[10px] sm:pt-1">{label}</dt>
      <dd
        className={`env-num text-env-ink min-w-0 text-[13px] break-all ${multiline ? "whitespace-pre-wrap" : ""}`}
      >
        {value === "" ? <span className="text-env-ink-dim">—</span> : value}
      </dd>
      {value !== "" && (
        <button
          type="button"
          onClick={() => void copy()}
          aria-label={`Copy ${label}`}
          className="text-env-ink-mid hover:text-env-ink hover:bg-env-cream-2 -my-1 flex size-8 items-center justify-center justify-self-start rounded-sm transition-colors"
        >
          {copied ? <Check size={14} strokeWidth={2} /> : <Copy size={14} strokeWidth={1.75} />}
        </button>
      )}
    </div>
  );
}
