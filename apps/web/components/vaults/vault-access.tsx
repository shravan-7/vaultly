"use client";

import { ArrowRight } from "lucide-react";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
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
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/format";
import { accessEndsLabel, useNow } from "@/lib/access/expiry";
import {
  useChangeVaultAccess,
  useGrantVaultAccess,
  useRevokeVaultAccess,
  useVaultAccess,
} from "@/lib/vaults/hooks";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { workspaceScopedKey } from "@/lib/workspace/resolve";
import { shownEmail } from "@/lib/service-accounts/identity";
import { serviceAccountService } from "@/services/service-accounts";
import { workspaceService } from "@/services/workspaces";
import type { Vault, VaultGrant, WorkspaceRole } from "@/types";

const personName = (p: { fullName: string; email: string }) => p.fullName || p.email;

/** How long a grant lasts. Each preset counts from when it's granted. */
export const GRANT_DURATIONS = [
  { value: "1h", label: "1 hour", ms: 60 * 60 * 1000 },
  { value: "1d", label: "1 day", ms: 24 * 60 * 60 * 1000 },
  { value: "7d", label: "7 days", ms: 7 * 24 * 60 * 60 * 1000 },
  { value: "30d", label: "30 days", ms: 30 * 24 * 60 * 60 * 1000 },
  { value: "permanent", label: "Permanent", ms: null },
] as const;

type Duration = (typeof GRANT_DURATIONS)[number]["value"];

/** The grant's end for a preset, from now; null for permanent. */
export function grantExpiry(duration: Duration, now = Date.now()): string | null {
  const ms = GRANT_DURATIONS.find((d) => d.value === duration)?.ms ?? null;
  return ms === null ? null : new Date(now + ms).toISOString();
}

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
    toast.success(
      "Access revoked",
      `${personName(revoking)} can no longer open ${vault.name}. Their share links into it were revoked.`,
    );
  };

  return (
    <section aria-labelledby="vault-access" className="border-border rounded-sm border">
      <header className="border-border flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
        <div>
          <h2 id="vault-access" className="text-foreground text-[15px] font-semibold">
            Access
          </h2>
          <p className="text-muted-foreground mt-0.5 text-[13px]">
            Owners and admins open every vault. Members and viewers need a grant.
          </p>
        </div>
        <button type="button" className={buttonStyles.outline} onClick={() => setGranting(true)}>
          <UserPlus size={14} strokeWidth={1.75} aria-hidden="true" />
          Grant access
        </button>
      </header>
      {access.isPending ? (
        <div className="bg-muted m-5 h-16 animate-pulse rounded-sm" aria-busy="true" />
      ) : access.isError ? (
        <div className="p-5">
          <LoadError what="who has access" onRetry={() => void access.refetch()} />
        </div>
      ) : (
        <ul className="divide-border-subtle divide-y" aria-label="People with access">
          {access.data.fullAccess.map((m) => (
            <AccessRow key={m.userId} name={personName(m)} email={m.email} role={m.role}>
              <span className="text-faint text-[12.5px]">Full access</span>
            </AccessRow>
          ))}
          {access.data.grants.map((g) => (
            <AccessRow
              key={g.userId}
              name={personName(g)}
              email={shownEmail(g.email)}
              role={g.role}
            >
              <span className="text-muted-foreground font-mono text-[12.5px] tabular-nums">
                {g.expiresAt ? accessEndsLabel(g.expiresAt, now) : "Permanent"}
              </span>
              <button
                type="button"
                className={buttonStyles.ghost}
                onClick={() => setExtending(g)}
                aria-label={`Extend ${personName(g)}'s access`}
              >
                Extend
              </button>
              <button
                type="button"
                className={buttonStyles.ghost}
                onClick={() => setRevoking(g)}
                aria-label={`Revoke ${personName(g)}'s access`}
              >
                Revoke
              </button>
            </AccessRow>
          ))}
          {access.data.grants.length === 0 && (
            <li className="text-faint px-5 py-4 text-[13px]">
              No members or viewers have been granted this vault.
            </li>
          )}
        </ul>
      )}
      <GrantAccessDialog
        open={granting}
        onOpenChange={setGranting}
        vault={vault}
        granted={access.data?.grants ?? []}
      />
      <ChangeAccessDialog grant={extending} onClose={() => setExtending(null)} vault={vault} />
      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => !open && setRevoking(null)}
        title={revoking ? `Revoke ${personName(revoking)}'s access?` : "Revoke access?"}
        description={`They won't be able to open ${vault.name}, and the share links they made into it stop working.`}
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
      <span className="min-w-0 flex-1">
        <span className="text-foreground block truncate text-[14px]">{name}</span>
        <span className="text-faint block truncate text-[12.5px]">
          {email} · {role}
        </span>
      </span>
      {children}
    </li>
  );
}

/** Someone a vault can be granted to: a member, a viewer or a service account. */
interface Grantee {
  userId: string;
  fullName: string;
  email: string;
  role: WorkspaceRole;
}

/**
 * Members and viewers, then the service accounts (Slice 8.1): who a vault
 * can be granted to. Owners and admins open every vault already.
 */
function useGrantableMembers(enabled: boolean) {
  const { current } = useCurrentWorkspace();
  const workspaceId = current?.id;
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "members", "grantable"),
    queryFn: async (): Promise<Grantee[]> => {
      const [page, accounts] = await Promise.all([
        workspaceService.members(workspaceId as string, 100),
        serviceAccountService.list(),
      ]);
      const people = page.members.filter((m) => m.role === "member" || m.role === "viewer");
      const services = accounts.map((sa) => ({
        userId: sa.id,
        fullName: sa.name,
        email: "service account",
        role: sa.role,
      }));
      return [...people, ...services];
    },
    enabled: !!workspaceId && enabled,
  });
}

function GrantAccessDialog({
  open,
  onOpenChange,
  vault,
  granted,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  vault: Vault;
  granted: VaultGrant[];
}) {
  const members = useGrantableMembers(open);
  const grant = useGrantVaultAccess(vault.id);
  const [userId, setUserId] = useState("");
  const [duration, setDuration] = useState<Duration>("permanent");
  const [error, setError] = useState<string | null>(null);
  const candidates = (members.data ?? []).filter(
    (m) => !granted.some((g) => g.userId === m.userId),
  );
  const chosen = candidates.find((m) => m.userId === userId) ?? candidates[0];

  const close = (next: boolean) => {
    if (grant.isPending) return;
    if (!next) {
      setUserId("");
      setDuration("permanent");
      setError(null);
    }
    onOpenChange(next);
  };

  const submit = async () => {
    if (!chosen) return;
    setError(null);
    try {
      const g = await grant.mutateAsync({
        userId: chosen.userId,
        expiresAt: grantExpiry(duration),
      });
      toast.success(
        "Access granted",
        `${personName(chosen)} can open ${vault.name}${g.expiresAt ? ` until ${formatDateTime(g.expiresAt)}` : ""}.`,
      );
      close(false);
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={close}
      title={`Grant access to ${vault.name}`}
      description="They'll be able to open the vault with what their role allows: viewers see secrets without their values."
      width="sm"
    >
      {members.isPending ? (
        <div className="bg-muted h-24 animate-pulse rounded-sm" aria-busy="true" />
      ) : members.isError ? (
        <LoadError what="the members" onRetry={() => void members.refetch()} />
      ) : candidates.length === 0 ? (
        <p className="text-muted-foreground text-[13.5px]">
          Every member, viewer and service account already has access. Invite people from Settings{" "}
          <ArrowRight
            size={11}
            strokeWidth={1.75}
            aria-hidden="true"
            className="relative top-[1px] inline-block"
          />{" "}
          Members.
        </p>
      ) : (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
          className="space-y-4"
        >
          <div>
            <label htmlFor="grant-person" className={labelStyles}>
              Who
            </label>
            <select
              id="grant-person"
              value={chosen?.userId ?? ""}
              onChange={(e) => setUserId(e.target.value)}
              disabled={grant.isPending}
              className={`${fieldStyles} mt-2`}
            >
              {candidates.map((m) => (
                <option key={m.userId} value={m.userId}>
                  {personName(m)} ({m.email}) · {m.role}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label htmlFor="grant-duration" className={labelStyles}>
              For
            </label>
            <select
              id="grant-duration"
              value={duration}
              onChange={(e) => setDuration(e.target.value as Duration)}
              disabled={grant.isPending}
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
              onClick={() => close(false)}
              disabled={grant.isPending}
            >
              Cancel
            </button>
            <button type="submit" className={buttonStyles.primary} disabled={grant.isPending}>
              {grant.isPending ? "Granting…" : "Grant access"}
            </button>
          </div>
        </form>
      )}
    </Modal>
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
