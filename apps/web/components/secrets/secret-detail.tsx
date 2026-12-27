import { useEffect, useState } from "react";
import { Link } from "@/components/link";
import { useRouter } from "@/lib/navigation";
import {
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
  toast,
} from "@/components/app";
import { VaultLoader } from "@/components/vaults/vault-loader";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { formatDate } from "@/lib/format";
import { useDocumentTitle } from "@/hooks/use-document-title";
import { useTrashDays } from "@/lib/instance";
import {
  useFindSecret,
  useRestoreSecret,
  useRevealSecret,
  useSecret,
  useSecretOutline,
  useTrashSecret,
} from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import { useShareLinksEnabled } from "@/lib/shares/hooks";
import { useCan } from "@/lib/workspace/permissions";
import type { Secret, Vault } from "@/types";
import { ExtendSecretDialog } from "./extend-secret-dialog";
import { FavoriteButton } from "./favorite-button";
import { HiddenValues } from "./hidden-values";
import { OpenedSheet, type OpenedValues } from "./opened-sheet";
import { PlaceSecretsDialog } from "./place-secrets-dialog";
import { MoreMenu, type MoreItem } from "@/components/app/more-menu";
import { SecretActivity, SecretFacts, WhoCanOpen } from "./secret-side";
import { ShareDialog } from "@/components/shares/share-dialog";
import { ShareLinkList } from "@/components/shares/share-link-list";
import { useSecretActions } from "./use-secret-actions";
import { ValuesPanel } from "./values-panel";
import { VersionHistory } from "./version-history";
import { Loading } from "@/components/app/loading";

/** Revealed values re-seal on their own after this long. */
const RESEAL_AFTER_MS = 60_000;

/**
 * SecretDetail - one secret: metadata always, values only when opened
 *
 * Values stay hidden until Reveal decrypts them on the server. Open, the
 * panel they're in says so and counts down; they can be copied one by one,
 * and hide again after a minute or on demand. They live only in this
 * component's state, never in the query cache.
 */
export function SecretDetail({ vaultId, secretId }: { vaultId: string; secretId: string }) {
  return (
    <div>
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
  // Asked for along with the secret, so its values are listed once, not twice.
  const outline = useSecretOutline(vault.id, secretId, useCan()("reveal_secrets"));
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

  const outlining = outline.isLoading && outline.failureCount === 0;
  if (
    isPending ||
    (!missing && !isError && outlining) ||
    (missing && (moved.isPending || movedTo))
  ) {
    return <Loading className="bg-muted h-40 rounded-sm" />;
  }
  if (missing) {
    return (
      <>
        <EmptyState
          headingLevel={1}
          icon={KeyRound}
          title="Secret not found"
          description="It isn't in this vault. It may be in one you can't open, or the link is wrong."
        />
      </>
    );
  }
  if (isLoadingError) {
    return <LoadError what="this secret" onRetry={() => void refetch()} />;
  }
  return (
    <>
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

  const outline = useSecretOutline(vault.id, secret.id, allowed("reveal_secrets"));
  const { ready } = useSecretActions(secret, outline.data);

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

  const more: MoreItem[] = [
    ...(allowed("edit_secrets")
      ? [
          {
            label: allowed("trash_secrets") ? "Move or copy" : "Copy to a vault",
            icon: FolderInput,
            onSelect: () => setPlacing(true),
          },
        ]
      : []),
    ...(allowed("trash_secrets")
      ? [{ label: "Delete", icon: Trash2, onSelect: () => setConfirmTrash(true) }]
      : []),
  ];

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
                <RotateCcw size={17} strokeWidth={1.75} aria-hidden="true" />
                Restore
              </button>
            )
          ) : (
            <>
              <FavoriteButton secretId={secret.id} />
              {allowed("edit_secrets") && (
                <Link
                  href={`/vaults/${vault.id}/secrets/${secret.id}/edit`}
                  className={buttonStyles.outline}
                >
                  <Pencil size={17} strokeWidth={1.75} aria-hidden="true" />
                  Edit
                </Link>
              )}
              {secret.status === "active" && allowed("share_secrets") && sharingOn && (
                <button
                  type="button"
                  className={buttonStyles.outline}
                  onClick={() => setSharing(true)}
                >
                  <Share2 size={17} strokeWidth={1.75} aria-hidden="true" />
                  Share
                </button>
              )}
              <MoreMenu items={more} />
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
          className="bg-warning-wash text-foreground mt-6 flex flex-wrap items-center justify-between gap-3 rounded-xl py-3 pr-3 pl-5 text-base"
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
          className="bg-warning-wash mt-6 flex flex-wrap items-center justify-between gap-3 rounded-xl py-3 pr-3 pl-5 text-base"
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
          className="bg-warning-wash mt-6 flex flex-wrap items-center justify-between gap-3 rounded-xl py-3 pr-3 pl-5 text-base"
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
        <p role="status" className="bg-muted text-foreground mt-6 rounded-xl px-5 py-4 text-base">
          This secret is in the trash. Restore it to edit it again.
        </p>
      )}

      <div className="mt-8 grid grid-cols-1 gap-x-14 gap-y-12 xl:grid-cols-[minmax(0,1fr)_320px]">
        <div className="min-w-0 space-y-12">
          <section aria-labelledby="values-heading">
            {values ? (
              <OpenedSheet
                spec={spec}
                values={values.fields}
                customFields={values.customFields}
                note="The audit log has a record that you opened it."
                sealDeadline={sealedAt}
                headingId="values-heading"
                action={
                  <button
                    type="button"
                    className={buttonStyles.primary}
                    onClick={() => setOpened(null)}
                  >
                    <EyeOff size={17} strokeWidth={1.75} aria-hidden="true" />
                    Hide
                  </button>
                }
              />
            ) : (
              <ValuesPanel
                open={false}
                title={
                  <h2 id="values-heading" className="text-foreground text-base tracking-normal">
                    Values
                  </h2>
                }
                action={
                  allowed("reveal_secrets") ? (
                    <button
                      type="button"
                      className={buttonStyles.primary}
                      onClick={() => void open()}
                      disabled={reveal.isPending}
                    >
                      <Eye size={17} strokeWidth={1.75} aria-hidden="true" />
                      {reveal.isPending ? "Decrypting…" : "Reveal"}
                    </button>
                  ) : (
                    <span className="pr-3 text-sm">Viewers can&apos;t open values</span>
                  )
                }
              >
                {outline.isLoading ? (
                  <Loading className="bg-muted/50 h-40" />
                ) : (
                  <HiddenValues
                    key={state}
                    vaultId={vault.id}
                    secretId={secret.id}
                    spec={spec}
                    outline={outline.data}
                    canOpen={allowed("reveal_secrets")}
                    hideAfterMs={RESEAL_AFTER_MS}
                  />
                )}
              </ValuesPanel>
            )}
            {ready.length > 0 && (
              <div className="mt-3 flex flex-wrap gap-2.5">
                {ready.map(({ label, icon: Icon, run }) => (
                  <button
                    key={label}
                    type="button"
                    className={buttonStyles.outline}
                    onClick={() => void run()}
                  >
                    <Icon size={17} strokeWidth={1.75} aria-hidden="true" />
                    {label}
                  </button>
                ))}
              </div>
            )}
          </section>

          {!trashed && allowed("share_secrets") && (
            <section aria-labelledby="share-heading">
              <h2 id="share-heading" className="mb-3">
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
        </div>
        <aside aria-label="About this secret" className="min-w-0 space-y-10 sm:max-xl:max-w-xl">
          <SecretFacts secret={secret} overdue={overdue} />
          {allowed("manage_vault_access") && <WhoCanOpen vault={vault} />}
          {allowed("view_audit") && <SecretActivity secretId={secret.id} />}
        </aside>
      </div>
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
