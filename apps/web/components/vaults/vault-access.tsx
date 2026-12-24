"use client";

import { useState } from "react";
import { UserPlus } from "lucide-react";
import {
  ConfirmDialog,
  LoadError,
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
  Person,
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/format";
import { accessEndsLabel, useNow } from "@/lib/access/expiry";
import { useChangeVaultAccess, useRevokeVaultAccess, useVaultAccess } from "@/lib/vaults/hooks";
import { shownEmail } from "@/lib/service-accounts/identity";
import type { Vault, VaultGrant } from "@/types";
import { Loading } from "@/components/app/loading";
import { ThroughGroup } from "@/components/groups/through-group";
import { GRANT_DURATIONS, grantExpiry, revokedText, type Duration } from "@/lib/access/grants";
import { GrantDialog } from "@/components/access/grant-dialog";

const personName = (p: { fullName: string; email: string }) => p.fullName || p.email;

/**
 * VaultAccessPanel - who can open this vault (Slice 3.1, owners and admins)
 *
 * Owners and admins open every vault, so they're listed as full access.
 * Members and viewers need a grant: permanent, or until a time. Revoking a
 * grant also ends the share links that person made into the vault. A grant
 * can be extended or shortened while it lasts (Slice 3.3).
 */
export function VaultAccessPanel({ vault }: { vault: Vault }) {
  const access = useVaultAccess(vault.id, true);
  const [granting, setGranting] = useState(false);
  const [revoking, setRevoking] = useState<VaultGrant | null>(null);
  const [extending, setExtending] = useState<VaultGrant | null>(null);
  const revoke = useRevokeVaultAccess(vault.id);
  const now = useNow();

  const onRevoke = async () => {
    if (!revoking) return;
    await revoke.mutateAsync(revoking.userId);
    const groups = (access.data?.grants ?? []).flatMap((g) =>
      g.group && g.userId === revoking.userId ? [g.group.name] : [],
    );
    toast.success("Access revoked", revokedText(personName(revoking), vault.name, groups));
  };

  return (
    <section aria-labelledby="vault-access" className="border-border bg-card rounded-xl border">
      <header className="border-border flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
        <div>
          <h2 id="vault-access" className="text-foreground text-[15px] font-semibold">
            Access
          </h2>
          <p className="text-muted-foreground mt-0.5 text-[13px]">
            Owners and admins open every vault. Members and viewers need a grant, or a group that
            has one.
          </p>
        </div>
        <button type="button" className={buttonStyles.outline} onClick={() => setGranting(true)}>
          <UserPlus size={14} strokeWidth={1.75} aria-hidden="true" />
          Grant access
        </button>
      </header>
      {access.isPending ? (
        <Loading className="bg-muted m-5 h-16 rounded-sm" />
      ) : access.isLoadingError ? (
        <div className="p-5">
          <LoadError what="who has access" onRetry={() => void access.refetch()} />
        </div>
      ) : (
        <ul className="divide-border-subtle divide-y" aria-label="People with access">
          {access.data.fullAccess.map((m) => (
            <AccessRow key={m.userId} name={personName(m)} email={m.email} role={m.role}>
              <span className="text-faint text-[13px]">Full access</span>
            </AccessRow>
          ))}
          {access.data.grants.map((g) => (
            <AccessRow
              key={`${g.userId}:${g.group?.id ?? ""}`}
              name={personName(g)}
              email={shownEmail(g.email)}
              role={g.role}
            >
              <span className="text-muted-foreground font-mono text-[13px] tabular-nums">
                {g.expiresAt ? accessEndsLabel(g.expiresAt, now) : "Permanent"}
              </span>
              {g.group ? (
                <ThroughGroup group={g.group} />
              ) : (
                <>
                  <button
                    type="button"
                    className={buttonStyles.ghost}
                    onClick={() => setExtending(g)}
                    aria-label={`Change ${personName(g)}'s access`}
                  >
                    Change
                  </button>
                  <button
                    type="button"
                    className={buttonStyles.ghost}
                    onClick={() => setRevoking(g)}
                    aria-label={`Revoke ${personName(g)}'s access`}
                  >
                    Revoke
                  </button>
                </>
              )}
            </AccessRow>
          ))}
          {access.data.grants.length === 0 && (
            <li className="text-faint px-5 py-4 text-[13px]">
              No members or viewers have been granted this vault.
            </li>
          )}
        </ul>
      )}
      {granting && (
        <GrantDialog
          vault={vault}
          onClose={() => setGranting(false)}
          without={(access.data?.grants ?? []).flatMap((g) => (g.group ? [] : [g.userId]))}
        />
      )}
      <ChangeAccessDialog grant={extending} onClose={() => setExtending(null)} vault={vault} />
      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => !open && setRevoking(null)}
        title={revoking ? `Revoke ${personName(revoking)}'s access?` : "Revoke access?"}
        description={`They won't be able to open ${vault.name}, and the share links they made into it stop working, unless a group they're in opens it.`}
        confirmLabel="Revoke access"
        onConfirm={onRevoke}
      />
    </section>
  );
}

function AccessRow({
  name,
  email,
  role,
  children,
}: {
  name: string;
  email: string;
  role: string;
  children: React.ReactNode;
}) {
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 px-5 py-3">
      <div className="min-w-0 flex-1 basis-56">
        <Person name={name} email={email}>
          {email} · {role}
        </Person>
      </div>
      {children}
    </li>
  );
}

/** Extend or shorten a live grant, counting from now (Slice 3.3). */
export function ChangeAccessDialog({
  grant,
  onClose,
  vault,
}: {
  grant: VaultGrant | null;
  onClose: () => void;
  vault: Pick<Vault, "id" | "name">;
}) {
  const change = useChangeVaultAccess(vault.id);
  const [duration, setDuration] = useState<Duration>("7d");
  const [error, setError] = useState<string | null>(null);

  const close = () => {
    if (change.isPending) return;
    setDuration("7d");
    setError(null);
    onClose();
  };

  const submit = async () => {
    if (!grant) return;
    setError(null);
    try {
      const g = await change.mutateAsync({
        userId: grant.userId,
        expiresAt: grantExpiry(duration),
      });
      toast.success(
        "Access changed",
        `${personName(grant)} can open ${vault.name} ${g.expiresAt ? `until ${formatDateTime(g.expiresAt)}` : "permanently"}.`,
      );
      close();
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open={grant !== null}
      onOpenChange={(open) => !open && close()}
      title={grant ? `Change ${personName(grant)}'s access` : "Change access"}
      description={
        grant?.expiresAt
          ? `Their access to ${vault.name} ends ${formatDateTime(grant.expiresAt)}. Pick a new end, counted from now.`
          : `Their access to ${vault.name} is permanent. Pick an end, counted from now.`
      }
      width="sm"
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
        className="space-y-4"
      >
        <div>
          <label htmlFor="change-duration" className={labelStyles}>
            Access for
          </label>
          <select
            id="change-duration"
            value={duration}
            onChange={(e) => setDuration(e.target.value as Duration)}
            disabled={change.isPending}
            className={`${fieldStyles} mt-2`}
          >
            {GRANT_DURATIONS.map((d) => (
              <option key={d.value} value={d.value}>
                {d.label}
              </option>
            ))}
          </select>
        </div>
        {error && (
          <p role="alert" className={fieldErrorStyles}>
            {error}
          </p>
        )}
        <div className="mt-6 flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={close}
            disabled={change.isPending}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary} disabled={change.isPending}>
            {change.isPending ? "Saving…" : "Save"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
