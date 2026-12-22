"use client";

import { useState } from "react";
import { Building2, Users } from "lucide-react";
import Link from "next/link";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  buttonStyles,
  fieldStyles,
  toast,
} from "@/components/app";
import { useSession } from "@/lib/auth";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDate } from "@/lib/format";
import { useCurrentWorkspace, useMemberActions, useMembers } from "@/lib/workspace/hooks";
import { ASSIGNABLE_ROLES, can, canManageMember } from "@/lib/workspace/permissions";
import type { Member, Workspace, WorkspaceRole } from "@/types";
import { InviteMembers } from "./invite-members";

const ROLE_LABEL: Record<WorkspaceRole, string> = {
  owner: "Owner",
  admin: "Admin",
  member: "Member",
  viewer: "Viewer",
  reader: "Reader",
};

const memberName = (m: Member) => m.fullName || m.email;

/**
 * MembersView - who belongs to the current workspace
 *
 * Every live member with their role and when they joined, owner first; you
 * are marked. Owners and admins invite people here (Slice 2.5), and change
 * the roles of, or remove, the people they manage (Slice 2.6): the owner
 * manages everyone else, an admin manages members and viewers. Nobody acts
 * on themselves here; leaving is in Settings → Workspace.
 */
export function MembersView() {
  const { current, isPending: workspacePending } = useCurrentWorkspace();
  const { user } = useSession();
  const { data, isPending, isLoadingError, refetch } = useMembers(current?.id);

  if (!workspacePending && !current) {
    return (
      <EmptyState
        icon={Building2}
        title="No workspace yet"
        description="Create a workspace first; its members live here."
        action={
          <Link href="/workspaces?new=1" className={`${buttonStyles.primary}`}>
            Create workspace
          </Link>
        }
      />
    );
  }
  if (workspacePending || isPending || !current) {
    return <div className="bg-muted h-40 animate-pulse rounded-sm" aria-busy="true" />;
  }
  if (isLoadingError) return <LoadError what="the members" onRetry={() => void refetch()} />;
  if (data.members.length === 0) {
    return (
      <EmptyState icon={Users} title="No members" description="Nobody is in this workspace." />
    );
  }

  return (
    <div className="space-y-8">
      {/* Both siblings are keyed to reset on workspace switch — with
          distinct prefixes, so the two never collide as React children. */}
      {can(current.role, "manage_members") && (
        <InviteMembers key={`invite-${current.id}`} workspace={current} />
      )}
      <MembersTable
        key={`members-${current.id}`}
        workspace={current}
        members={data.members}
        total={data.meta.total}
        youId={user?.id}
      />
    </div>
  );
}

function MembersTable({
  workspace,
  members,
  total,
  youId,
}: {
  workspace: Workspace;
  members: Member[];
  total: number;
  youId: string | undefined;
}) {
  const actions = useMemberActions(workspace.id);
  const [removing, setRemoving] = useState<Member | null>(null);
  const manages = can(workspace.role, "manage_members");

  const changeRole = async (member: Member, role: WorkspaceRole) => {
    try {
      const changed = await actions.changeRole.mutateAsync({ userId: member.userId, role });
      toast.success(
        `${memberName(member)} is now ${ROLE_LABEL[role].toLowerCase()}`,
        changed.twoFactorRequired
          ? "They must turn on two-factor authentication before they can work as one."
          : undefined,
      );
    } catch (err) {
      toast.error("Role not changed", getErrorMessage(err));
    }
  };

  const remove = async () => {
    if (!removing) return;
    await actions.remove.mutateAsync(removing.userId);
    toast.success(`${memberName(removing)} was removed`, "Their share links were revoked.");
  };

  return (
    <section aria-labelledby="members-heading" className="border-border rounded-sm border">
      <header className="border-border flex flex-wrap items-baseline justify-between gap-2 border-b px-5 py-4">
        <h2 id="members-heading" className="text-foreground text-[15px] font-semibold">
          Members of {workspace.name}
        </h2>
        <span className="text-faint font-mono text-[12px] tabular-nums">
          {total} {total === 1 ? "member" : "members"}
        </span>
      </header>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[520px] text-left">
          <thead>
            <tr className="border-border bg-panel border-b">
              <th scope="col" className="microcap px-5 py-3 font-normal">
                Member
              </th>
              <th scope="col" className="microcap px-5 py-3 font-normal">
                Role
              </th>
              <th scope="col" className="microcap px-5 py-3 font-normal">
                Joined
              </th>
              {manages && (
                <th scope="col" className="px-5 py-3">
                  <span className="sr-only">Actions</span>
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {members.map((m) => (
              <MemberRow
                key={m.userId}
                member={m}
                isYou={m.userId === youId}
                callerRole={workspace.role}
                showActions={manages}
                busy={
                  actions.changeRole.isPending && actions.changeRole.variables?.userId === m.userId
                }
                onRoleChange={(role) => void changeRole(m, role)}
                onRemove={() => setRemoving(m)}
              />
            ))}
          </tbody>
        </table>
      </div>
      {total > members.length && (
        <p className="text-faint border-border border-t px-5 py-3 font-mono text-[12px] tabular-nums">
          Showing {members.length} of {total} members.
        </p>
      )}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={removing ? `Remove ${memberName(removing)} from ${workspace.name}?` : ""}
        description="Their share links will be revoked. Their secrets and history stay in the workspace, and you can invite them again later."
        confirmLabel="Remove"
        onConfirm={remove}
      />
    </section>
  );
}

function MemberRow({
  member,
  isYou,
  callerRole,
  showActions,
  busy,
  onRoleChange,
  onRemove,
}: {
  member: Member;
  isYou: boolean;
  callerRole: WorkspaceRole;
  showActions: boolean;
  busy: boolean;
  onRoleChange: (role: WorkspaceRole) => void;
  onRemove: () => void;
}) {
  const manageable = !isYou && canManageMember(callerRole, member.role);
  const name = memberName(member);
  return (
    <tr className="border-border-subtle border-b last:border-b-0">
      <td className="px-5 py-3.5">
        <div className="flex items-center gap-2.5">
          <span className="text-foreground truncate text-[14px] font-medium">{name}</span>
          {isYou && (
            <span className="border-sage-line text-sage rounded-sm border px-1.5 py-0.5 font-mono text-[11px] tracking-[0.14em] uppercase tabular-nums">
              you
            </span>
          )}
          {/* Who has two-factor on, for those who manage members (Slice 4.5). */}
          {can(callerRole, "manage_members") && member.twoFactorEnabled && (
            <span
              title="Two-factor authentication is on"
              aria-label="Two-factor authentication on"
              className="border-border text-foreground rounded-sm border px-1.5 py-0.5 font-mono text-[11px] tracking-[0.14em] uppercase tabular-nums"
            >
              2FA
            </span>
          )}
        </div>
        <span className="text-faint mt-0.5 block font-mono text-[12px] tabular-nums">
          {member.email}
        </span>
        {can(callerRole, "manage_vault_access") &&
          (member.role === "member" || member.role === "viewer") && (
            <Link
              href={`/access?userId=${member.userId}`}
              className="text-sage mt-1 inline-block text-[12px] underline"
              aria-label={`${name}'s vault access`}
            >
              Vault access
            </Link>
          )}
      </td>
      <td className="px-5 py-3.5">
        {manageable ? (
          <select
            aria-label={`Role for ${name}`}
            value={member.role}
            disabled={busy}
            onChange={(e) => onRoleChange(e.target.value as WorkspaceRole)}
            className={`${fieldStyles} w-auto py-1.5`}
          >
            {ASSIGNABLE_ROLES[callerRole].map((r) => (
              <option key={r} value={r}>
                {ROLE_LABEL[r]}
              </option>
            ))}
          </select>
        ) : (
          <span
            className={`rounded-sm border px-1.5 py-0.5 font-mono text-[11px] font-semibold tabular-nums ${
              member.role === "owner"
                ? "border-sage-line bg-sage-wash text-sage"
                : "border-border text-foreground"
            }`}
          >
            {ROLE_LABEL[member.role]}
          </span>
        )}
      </td>
      <td className="text-muted-foreground px-5 py-3.5 font-mono text-[12.5px] tabular-nums">
        {formatDate(member.joinedAt)}
      </td>
      {showActions && (
        <td className="px-5 py-3.5 text-right">
          {manageable && (
            <button
              type="button"
              className={`${buttonStyles.ghost} h-8 px-3`}
              aria-label={`Remove ${name}`}
              onClick={onRemove}
            >
              Remove
            </button>
          )}
        </td>
      )}
    </tr>
  );
}
