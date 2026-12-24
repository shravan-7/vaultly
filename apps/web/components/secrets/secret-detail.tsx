"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  ArrowLeft,
  Eye,
  EyeOff,
  FolderInput,
  KeyRound,
  Pencil,
  RotateCcw,
  Share2,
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
import { formatDate, formatDateTime } from "@/lib/format";
import { useDocumentTitle } from "@/hooks/use-document-title";
import { useTrashDays } from "@/lib/instance";
import {
  useFindSecret,
  useRestoreSecret,
  useRevealSecret,
  useSecret,
  useTrashSecret,
} from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import { useShareLinksEnabled } from "@/lib/shares/hooks";
import { useCan } from "@/lib/workspace/permissions";
import type { Secret, Vault } from "@/types";
import { EnvBadge, StatusBadge, TagChip } from "./badges";
import { ExtendSecretDialog } from "./extend-secret-dialog";
import { FavoriteButton } from "./favorite-button";
import { HiddenValues } from "./hidden-values";
import { OpenedSheet, type OpenedValues } from "./opened-sheet";
import { PlaceSecretsDialog } from "./place-secrets-dialog";
import { ShareDialog } from "@/components/shares/share-dialog";
import { ShareLinkList } from "@/components/shares/share-link-list";
import { VersionHistory } from "./version-history";
import { Loading } from "@/components/app/loading";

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
  const {
    data: secret,
    isPending,
    isError,
    isLoadingError,
    error,
    refetch,
  } = useSecret(vault.id, secretId);
  const router = useRouter();
  // It may have been moved since this address was saved.
  const missing = isError && getErrorCode(error) === "not_found";
  const moved = useFindSecret(secretId, missing);
  const movedTo = moved.data && moved.data.vaultId !== vault.id ? moved.data.vaultId : null;
  useEffect(() => {
    if (missing && movedTo) router.replace(`/vaults/${movedTo}/secrets/${secretId}`);
  }, [missing, movedTo, router, secretId]);
  // The tab names the secret once it loads; until then the route's own
  // title ("Secret | Vaultly") stands.
  useDocumentTitle(secret?.label);

  const back = (
    <Link
      href={`/vaults/${vault.id}`}
      className="text-muted-foreground hover:text-foreground mb-6 inline-flex items-center gap-1.5 text-[13px] transition-colors"
    >
      <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
      {vault.name}
    </Link>
  );

  if (isPending || (missing && (moved.isPending || movedTo))) {
    return (
      <>
        {back}
        <Loading className="bg-muted h-40 rounded-sm" />
      </>
    );
  }
  if (missing) {
    return (
      <>
        {back}
        <EmptyState
          icon={KeyRound}
          title="Secret not found"
          description="It isn't in this vault. It may be in one you can't open, or the link is wrong."
        />
      </>
    );
  }
  if (isLoadingError) {
    return (
      <>
        {back}
        <LoadError what="this secret" onRetry={() => void refetch()} />
      </>
    );
  }
  return (
    <>
      {back}
      <SecretView key={secret.id} vault={vault} secret={secret} />
    </>
  );
}

// Exported for its role tests (secret-detail.test.tsx).
export function SecretView({ vault, secret }: { vault: Vault; secret: Secret }) {
  const router = useRouter();
  const spec = secretTypeSpec(secret.type);
  const reveal = useRevealSecret(vault.id, secret.id);
  const trash = useTrashSecret(vault.id, secret.id);
  const restore = useRestoreSecret(vault.id, secret.id);
  const [opened, setOpened] = useState<{ values: OpenedValues; of: string } | null>(null);
  const [sealedAt, setSealedAt] = useState(0);
  const [confirmTrash, setConfirmTrash] = useState(false);
  const [sharing, setSharing] = useState(false);
  const sharingOn = useShareLinksEnabled();
  const [extending, setExtending] = useState(false);
  const [placing, setPlacing] = useState(false);
  const trashed = secret.status === "trashed";
  const trashDays = useTrashDays();
  // As of when the page opened; the next look at the secret asks again.
  const [now] = useState(() => Date.now());
  const overdue =
    !trashed && !!secret.rotationDueAt && new Date(secret.rotationDueAt).getTime() <= now;
  // A new version or a restore seals the values again. Only them: someone
  // else's change must not close a dialog showing a link that's shown once.
  const state = `${secret.currentVersionNumber}:${secret.status}`;
  const values = opened?.of === state ? opened.values : null;
  // What this role may do (ADR-042); the API enforces the same.
  const allowed = useCan();

  // Re-seal on a timer, and always on the way out.
  useEffect(() => {
    if (!opened) return;
    const timer = setTimeout(() => setOpened(null), RESEAL_AFTER_MS);
    return () => clearTimeout(timer);
  }, [opened]);

  const open = async () => {
    try {
      const revealed = await reveal.mutateAsync();
      setSealedAt(Date.now() + RESEAL_AFTER_MS);
      setOpened({
        values: { fields: revealed.fields ?? {}, customFields: revealed.customFields ?? [] },
        of: state,
      });
      toast.success("Secret revealed", "The audit log has a record of it.");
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
            allowed("trash_secrets") && (
              <button
                type="button"
                className={buttonStyles.primary}
                onClick={() => void onRestore()}
                disabled={restore.isPending}
              >
                <RotateCcw size={14} strokeWidth={1.75} aria-hidden="true" />
                Restore
              </button>
            )
          ) : (
            <>
              <FavoriteButton secretId={secret.id} />
              {allowed("edit_secrets") && (
                <Link
                  href={`/vaults/${vault.id}/secrets/${secret.id}/edit`}
                  className={`${buttonStyles.outline}`}
                >
                  <Pencil size={14} strokeWidth={1.75} aria-hidden="true" />
                  Edit
                </Link>
              )}
              {secret.status === "active" && allowed("share_secrets") && sharingOn && (
                <button
                  type="button"
                  className={buttonStyles.outline}
                  onClick={() => setSharing(true)}
                >
                  <Share2 size={14} strokeWidth={1.75} aria-hidden="true" />
                  Share
                </button>
              )}
              {allowed("edit_secrets") && (
                <button
                  type="button"
                  className={buttonStyles.outline}
                  onClick={() => setPlacing(true)}
                >
                  <FolderInput size={14} strokeWidth={1.75} aria-hidden="true" />
                  {allowed("trash_secrets") ? "Move or copy" : "Copy"}
                </button>
              )}
              {allowed("trash_secrets") && (
                <button
                  type="button"
                  className={buttonStyles.ghost}
                  onClick={() => setConfirmTrash(true)}
                >
                  <Trash2 size={14} strokeWidth={1.75} aria-hidden="true" />
                  Delete
                </button>
              )}
            </>
          )
        }
      />

      {placing && (
        <PlaceSecretsDialog
          vault={vault}
          secrets={[secret]}
          open
          onOpenChange={setPlacing}
          onDone={(_, to, [id]) => router.push(`/vaults/${to}/secrets/${id}`)}
        />
      )}

      {secret.status === "expired" && secret.expiresAt && (
        <div
          role="status"
          className="border-border text-foreground mt-6 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-dashed px-4 py-3 text-[13.5px]"
        >
          <p>
            This secret expired on {formatDate(secret.expiresAt)}. It&apos;s still readable; rotate
            it and set a new date to make it active again.
          </p>
          {allowed("edit_secrets") && (
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={() => setExtending(true)}
            >
              Extend
            </button>
          )}
        </div>
      )}

      {secret.expiringSoon && secret.expiresAt && (
        <div
          role="status"
          className="border-warning/40 text-warning bg-warning-wash mt-6 flex flex-wrap items-center justify-between gap-3 rounded-lg border px-4 py-3 text-[13.5px]"
        >
          <p className="text-foreground">
            Expires on {formatDate(secret.expiresAt)}. Extend or rotate it before then.
          </p>
          {allowed("edit_secrets") && (
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={() => setExtending(true)}
            >
              Extend
            </button>
          )}
        </div>
      )}

      {overdue && secret.rotationDueAt && (
        <div
          role="status"
          className="border-warning/40 bg-warning-wash mt-6 flex flex-wrap items-center justify-between gap-3 rounded-lg border px-4 py-3 text-[13.5px]"
        >
          <p className="text-foreground">
            Due to change on {formatDate(secret.rotationDueAt)}. Give it a new value where it&apos;s
            used, then here.
          </p>
          {allowed("edit_secrets") && (
            <Link
              href={`/vaults/${vault.id}/secrets/${secret.id}/edit`}
              className={buttonStyles.outline}
            >
              Change it
            </Link>
          )}
        </div>
      )}

      {trashed && (
        <p
          role="status"
          className="border-border text-foreground mt-6 rounded-lg border border-dashed px-4 py-3 text-[13.5px]"
        >
          This secret is in the trash. Restore it to edit it again.
        </p>
      )}

      <dl className="text-muted-foreground mt-5 flex flex-wrap items-center gap-x-6 gap-y-2.5 font-mono text-[13px] tabular-nums">
        <div className="flex items-center gap-2">
          <dt className="sr-only">Type</dt>
          <dd className="text-foreground">{spec.label}</dd>
        </div>
        {secret.environmentTag !== "other" && (
          <div className="flex items-center gap-2">
            <dt className="sr-only">Environment</dt>
            <dd>
              <EnvBadge env={secret.environmentTag} />
            </dd>
          </div>
        )}
        <StatusBadge status={secret.status} />
        <div className="flex gap-1.5">
          <dt>version</dt>
          <dd className="text-foreground tabular-nums">{secret.currentVersionNumber}</dd>
        </div>
        {secret.expiresAt && (
          <div className="flex gap-1.5">
            <dt>{secret.status === "expired" ? "expired" : "expires"}</dt>
            <dd className="text-foreground">{formatDate(secret.expiresAt)}</dd>
          </div>
        )}
        {secret.rotationDueAt && !overdue && (
          <div className="flex gap-1.5">
            <dt>change by</dt>
            <dd className="text-foreground">{formatDate(secret.rotationDueAt)}</dd>
          </div>
        )}
        <div className="flex gap-1.5">
          <dt>updated</dt>
          <dd className="text-foreground">{formatDateTime(secret.updatedAt)}</dd>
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
            Values {values ? "· shown" : "· hidden"}
          </h2>
          {!allowed("reveal_secrets") ? (
            <span className="text-faint font-mono text-[13px] tabular-nums">
              Viewers can&apos;t open values
            </span>
          ) : values ? (
            <button type="button" className={buttonStyles.ghost} onClick={() => setOpened(null)}>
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
          <OpenedSheet
            spec={spec}
            values={values.fields}
            customFields={values.customFields}
            note="Hidden again on its own."
            sealDeadline={sealedAt}
            sealTotalMs={RESEAL_AFTER_MS}
          />
        ) : (
          <HiddenValues
            key={state}
            vaultId={vault.id}
            secretId={secret.id}
            spec={spec}
            canOpen={allowed("reveal_secrets")}
            hideAfterMs={RESEAL_AFTER_MS}
          />
        )}
      </section>

      {!trashed && allowed("share_secrets") && (
        <section aria-labelledby="share-heading" className="mt-10">
          <h2 id="share-heading" className={`${labelStyles} mb-3`}>
            Active share links
          </h2>
          <ShareLinkList
            secretId={secret.id}
            emptyText={
              sharingOn
                ? "Not shared. Share creates a link for someone without an account."
                : "Not shared. Share links are turned off on this instance."
            }
          />
        </section>
      )}

      <VersionHistory vault={vault} secret={secret} />
      <ShareDialog vaultId={vault.id} secret={secret} open={sharing} onOpenChange={setSharing} />
      <ExtendSecretDialog secret={secret} open={extending} onOpenChange={setExtending} />

      <ConfirmDialog
        open={confirmTrash}
        onOpenChange={setConfirmTrash}
        title={`Move ${secret.label} to the trash?`}
        description={`It stops showing in the vault. You can restore it from the trash for ${trashDays} ${trashDays === 1 ? "day" : "days"}; then it's deleted for good.`}
        confirmLabel="Move to trash"
        onConfirm={onTrash}
      />
    </>
  );
}
