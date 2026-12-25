"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "@/lib/zod";
import { ArrowLeft, KeyRound } from "lucide-react";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { RequirePermission } from "@/components/app/require-permission";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { formatDate, formatDateTime } from "@/lib/format";
import { useGrants } from "@/lib/access/review";
import { GrantRow } from "@/components/access/access-view";
import { GrantDialog } from "@/components/access/grant-dialog";
import { knownSecretsHref } from "@/components/audit/known-secrets-view";
import { ShowMore } from "@/components/app/show-more";
import { useServiceAccount, useServiceAccountActions } from "@/lib/service-accounts/hooks";
import type {
  CreatedServiceToken,
  ServiceAccountDetail,
  ServiceAccountRole,
  ServiceToken,
} from "@/types";
import { SA_ROLE_HINT, SA_ROLE_LABEL } from "./service-accounts-view";
import { Loading } from "@/components/app/loading";
import { CopyButton } from "@/components/app/copy-button";

const TOKEN_NAME_MAX = 100;

/** Token lifetimes offered; "never" leaves it without an expiry. */
const LIFETIMES = [
  { value: "30", label: "30 days" },
  { value: "90", label: "90 days" },
  { value: "365", label: "1 year" },
  { value: "never", label: "No expiry" },
] as const;

type Lifetime = (typeof LIFETIMES)[number]["value"];

/**
 * ServiceAccountDetailView - one service account (Slice 8.1)
 *
 * Its role, the vaults it can open and its tokens. A new
 * token's value is shown once, in the dialog that created it.
 */
export function ServiceAccountDetailView({ id }: { id: string }) {
  return (
    <RequirePermission
      permission="manage_members"
      what="Service accounts"
      who="admins and the owner"
    >
      <Detail id={id} />
    </RequirePermission>
  );
}

function Detail({ id }: { id: string }) {
  const { data, isPending, isError, isLoadingError, error, refetch } = useServiceAccount(id);

  if (isPending) return <Loading className="bg-muted h-64 rounded-sm" />;
  if (isError && getErrorCode(error) === "not_found") {
    return (
      <EmptyState
        icon={KeyRound}
        title="Service account not found"
        description="It may have been deleted."
        action={
          <Link href="/settings/service-accounts" className={buttonStyles.outline}>
            All service accounts
          </Link>
        }
      />
    );
  }
  if (isLoadingError) {
    return <LoadError what="the service account" onRetry={() => void refetch()} />;
  }
  return <AccountPage account={data} />;
}

function AccountPage({ account }: { account: ServiceAccountDetail }) {
  const router = useRouter();
  const actions = useServiceAccountActions();
  const [minting, setMinting] = useState(false);
  const [revoking, setRevoking] = useState<ServiceToken | null>(null);
  const [deleting, setDeleting] = useState(false);

  const changeRole = async (role: ServiceAccountRole) => {
    try {
      await actions.update.mutateAsync({ id: account.id, role });
      toast.success(`${account.name} is now a ${SA_ROLE_LABEL[role].toLowerCase()}`);
    } catch (err) {
      toast.error("Role not changed", getErrorMessage(err));
    }
  };

  const revoke = async () => {
    if (!revoking) return;
    await actions.revokeToken.mutateAsync({ id: account.id, tokenId: revoking.id });
    toast.success(`${revoking.name} revoked`, "It stopped working at once.");
  };

  const remove = async () => {
    await actions.remove.mutateAsync(account.id);
    toast.success(`${account.name} deleted`, "Its tokens and vault access ended.");
    router.push("/settings/service-accounts");
  };

  return (
    <div className="space-y-8">
      <div>
        <Link
          href="/settings/service-accounts"
          className="text-muted-foreground hover:text-foreground inline-flex items-center gap-1.5 text-[13px]"
        >
          <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
          Service accounts
        </Link>
        <div className="mt-3 flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <h2 className="text-foreground truncate text-[19px] font-semibold tracking-[-0.01em]">
              {account.name}
            </h2>
            <p className="text-faint mt-1 font-mono text-[13px] tabular-nums">
              Created {formatDate(account.createdAt)}
              {account.createdByName ? ` by ${account.createdByName}` : ""}
            </p>
          </div>
          <div className="flex gap-2">
            <Link href={knownSecretsHref(account.id)} className={buttonStyles.ghost}>
              What it knows
            </Link>
            <button type="button" className={buttonStyles.ghost} onClick={() => setDeleting(true)}>
              Delete
            </button>
          </div>
        </div>
      </div>

      <section
        aria-labelledby="sa-access"
        className="border-border bg-card space-y-4 rounded-xl border p-5"
      >
        <h3 id="sa-access" className="text-foreground text-[15px] font-semibold">
          Role
        </h3>
        <div className="flex flex-wrap items-end gap-4">
          <div>
            <label htmlFor="sa-role-change" className={labelStyles}>
              Role
            </label>
            <select
              id="sa-role-change"
              value={account.role}
              disabled={actions.update.isPending}
              onChange={(e) => void changeRole(e.target.value as ServiceAccountRole)}
              className={`${fieldStyles} mt-2 w-auto! py-1.5!`}
            >
              <option value="reader">Reader</option>
              <option value="member">Member</option>
            </select>
          </div>
          <p className="text-muted-foreground pb-2 text-[13px]">{SA_ROLE_HINT[account.role]}.</p>
        </div>
      </section>

      <AccountVaults account={account} />

      <section aria-labelledby="sa-tokens" className="border-border bg-card rounded-xl border">
        <header className="border-border flex flex-wrap items-center justify-between gap-2 border-b px-5 py-4">
          <h3 id="sa-tokens" className="text-foreground text-[15px] font-semibold">
            Tokens
          </h3>
          <button type="button" className={buttonStyles.primary} onClick={() => setMinting(true)}>
            New token
          </button>
        </header>
        {account.tokens.length === 0 ? (
          <p className="text-muted-foreground px-5 py-6 text-[13.5px]">
            No tokens yet. Create one for each place it runs, so each can be revoked alone.
          </p>
        ) : (
          <TokensTable tokens={account.tokens} onRevoke={setRevoking} />
        )}
      </section>

      <NewTokenDialog account={account} open={minting} onOpenChange={setMinting} />
      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => {
          if (!open) setRevoking(null);
        }}
        title={revoking ? `Revoke ${revoking.name}?` : ""}
        description="Anything using it stops working at once. This can't be undone."
        confirmLabel="Revoke"
        onConfirm={revoke}
      />
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${account.name}?`}
        description="Its tokens stop working at once and its vault access ends. The audit log keeps what it did."
        confirmLabel="Delete"
        onConfirm={remove}
      />
    </div>
  );
}

/** The vaults it can open: granted and taken back here. */
function AccountVaults({ account }: { account: ServiceAccountDetail }) {
  const query = useGrants({ userId: account.id }, "person");
  const [granting, setGranting] = useState(false);
  const grants = query.data?.pages.flatMap((p) => p.grants) ?? [];
  return (
    <section aria-labelledby="sa-vaults" className="border-border bg-card rounded-xl border">
      <header className="border-border flex flex-wrap items-center justify-between gap-2 border-b px-5 py-4">
        <h3 id="sa-vaults" className="text-foreground text-[15px] font-semibold">
          Vaults
        </h3>
        <button type="button" className={buttonStyles.outline} onClick={() => setGranting(true)}>
          Grant access
        </button>
      </header>
      {query.isPending ? (
        <Loading className="bg-muted m-5 h-16 rounded-sm" />
      ) : query.isLoadingError ? (
        <div className="p-5">
          <LoadError what="its vaults" onRetry={() => void query.refetch()} />
        </div>
      ) : grants.length === 0 ? (
        <p className="text-muted-foreground px-5 py-6 text-[13.5px]">
          It can&apos;t open any vault yet, so its tokens read nothing.
        </p>
      ) : (
        <ul aria-label="Vaults it can open" className="divide-border-subtle divide-y">
          {grants.map((g) => (
            <GrantRow key={g.vaultId} grant={g} name="vault" groups={[]} />
          ))}
        </ul>
      )}
      <ShowMore query={query} />
      {granting && (
        <GrantDialog
          person={account}
          without={grants.map((g) => g.vaultId)}
          onClose={() => setGranting(false)}
        />
      )}
    </section>
  );
}

/** Whether a token still works at `now` (ms). */
function isLive(t: ServiceToken, now: number): boolean {
  return !t.revokedAt && (!t.expiresAt || new Date(t.expiresAt).getTime() > now);
}

function tokenState(t: ServiceToken, now: number): string {
  if (t.revokedAt) return `revoked ${formatDate(t.revokedAt)}`;
  if (!isLive(t, now) && t.expiresAt) {
    return `expired ${formatDate(t.expiresAt)}`;
  }
  return t.expiresAt ? `expires ${formatDate(t.expiresAt)}` : "no expiry";
}

function TokensTable({
  tokens,
  onRevoke,
}: {
  tokens: ServiceToken[];
  onRevoke: (t: ServiceToken) => void;
}) {
  // When the page opened: what counts as expired.
  const [now] = useState(() => Date.now());
  return (
    <div
      role="region"
      aria-label="Tokens, scrolls sideways"
      tabIndex={0}
      className="overflow-x-auto"
    >
      <table className="w-full min-w-[560px] text-left">
        <thead>
          <tr className="border-border border-b">
            <th scope="col" className="microcap px-5 py-3 font-normal">
              Token
            </th>
            <th scope="col" className="microcap px-5 py-3 font-normal">
              State
            </th>
            <th scope="col" className="microcap px-5 py-3 font-normal">
              Last used
            </th>
            <th scope="col" className="px-5 py-3">
              <span className="sr-only">Actions</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {tokens.map((t) => {
            const live = isLive(t, now);
            return (
              <tr key={t.id} className="border-border-subtle border-b last:border-b-0">
                <td className="px-5 py-3.5">
                  <span
                    className={`text-[14px] font-medium ${live ? "text-foreground" : "text-faint line-through"}`}
                  >
                    {t.name}
                  </span>
                  <span className="text-faint mt-0.5 block font-mono text-[13px] tabular-nums">
                    {t.prefix}…
                  </span>
                </td>
                <td className="text-muted-foreground px-5 py-3.5 font-mono text-[13px] tabular-nums">
                  {tokenState(t, now)}
                </td>
                <td className="text-muted-foreground px-5 py-3.5 font-mono text-[13px] tabular-nums">
                  {t.lastUsedAt ? formatDateTime(t.lastUsedAt) : "never"}
                </td>
                <td className="px-5 py-3.5 text-right">
                  {live && (
                    <button
                      type="button"
                      className={`${buttonStyles.ghost} h-8 px-3`}
                      aria-label={`Revoke ${t.name}`}
                      onClick={() => onRevoke(t)}
                    >
                      Revoke
                    </button>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

const tokenSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Name is required")
    .max(TOKEN_NAME_MAX, `Name must be at most ${TOKEN_NAME_MAX} characters`),
  lifetime: z.enum(["30", "90", "365", "never"]),
});

type TokenValues = z.infer<typeof tokenSchema>;

function expiryFor(lifetime: Lifetime): string | null {
  if (lifetime === "never") return null;
  return new Date(Date.now() + Number(lifetime) * 24 * 60 * 60 * 1000).toISOString();
}

function NewTokenDialog({
  account,
  open,
  onOpenChange,
}: {
  account: ServiceAccountDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { createToken } = useServiceAccountActions();
  const [created, setCreated] = useState<CreatedServiceToken | null>(null);
  const {
    register,
    handleSubmit,
    reset,
    setError,
    formState: { errors },
  } = useForm<TokenValues>({
    resolver: zodResolver(tokenSchema),
    defaultValues: { name: "", lifetime: "90" },
  });

  const close = (next: boolean) => {
    if (createToken.isPending) return;
    if (!next) {
      // The value is gone for good once the dialog closes, from the
      // mutation's result too.
      createToken.reset();
      setCreated(null);
      reset();
    }
    onOpenChange(next);
  };

  const onSubmit = async (values: TokenValues) => {
    try {
      const t = await createToken.mutateAsync({
        id: account.id,
        name: values.name,
        expiresAt: expiryFor(values.lifetime),
      });
      setCreated(t);
    } catch (err) {
      setError("name", { message: getErrorMessage(err) });
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={close}
      holdOpen={created !== null}
      title={created ? "Token created" : `New token for ${account.name}`}
      description={
        created
          ? "Copy it now: it won't be shown again. Store it as a secret where it runs, e.g. VAULTLY_TOKEN."
          : "Name it for where it will run, so you know which to revoke."
      }
    >
      {created ? (
        <div className="space-y-5">
          <div className="border-border-subtle flex items-center gap-2 rounded-sm border px-3 py-2.5">
            <code
              className="text-foreground min-w-0 flex-1 font-mono text-[13px] break-all tabular-nums"
              aria-label="Token"
            >
              {created.token}
            </code>
            <CopyButton value={created.token} what="token" />
          </div>
          <p className="text-muted-foreground font-mono text-[13px] tabular-nums">
            {created.expiresAt ? `Expires ${formatDateTime(created.expiresAt)}` : "No expiry"}
          </p>
          <div className="flex justify-end">
            <button type="button" className={buttonStyles.primary} onClick={() => close(false)}>
              Done
            </button>
          </div>
        </div>
      ) : (
        <form onSubmit={handleSubmit(onSubmit)} noValidate className="space-y-5">
          <div>
            <label htmlFor="token-name" className={labelStyles}>
              Name
            </label>
            <input
              id="token-name"
              autoComplete="off"
              autoFocus
              maxLength={TOKEN_NAME_MAX}
              placeholder="GitHub Actions"
              aria-invalid={errors.name ? true : undefined}
              aria-describedby={errors.name ? "token-name-error" : undefined}
              disabled={createToken.isPending}
              {...register("name")}
              className={`${fieldStyles} mt-2`}
            />
            {errors.name && (
              <p id="token-name-error" role="alert" className={fieldErrorStyles}>
                {errors.name.message}
              </p>
            )}
          </div>
          <div>
            <label htmlFor="token-lifetime" className={labelStyles}>
              Expires
            </label>
            <select
              id="token-lifetime"
              disabled={createToken.isPending}
              {...register("lifetime")}
              className={`${fieldStyles} mt-2`}
            >
              {LIFETIMES.map((l) => (
                <option key={l.value} value={l.value}>
                  {l.label}
                </option>
              ))}
            </select>
          </div>
          <div className="flex justify-end gap-2">
            <button type="button" className={buttonStyles.ghost} onClick={() => close(false)}>
              Cancel
            </button>
            <button type="submit" className={buttonStyles.primary} disabled={createToken.isPending}>
              {createToken.isPending ? "Creating…" : "Create token"}
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
}
