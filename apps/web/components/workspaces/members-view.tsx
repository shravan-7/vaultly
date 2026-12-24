"use client";

import { useState } from "react";
import { Building2, Users } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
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
import { knownSecretsHref } from "@/components/audit/known-secrets-view";
import { InviteMembers } from "./invite-members";
import { Loading } from "@/components/app/loading";

const ROLE_LABEL: Record<WorkspaceRole, string> = {
  owner: "Owner",
  admin: "Admin",
  member: "Member",
  viewer: "Viewer",
  reader: "Reader",
};

/** With more members than this, the list can be searched. */
const FINDABLE = 8;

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
    return <Loading className="bg-muted h-40 rounded-sm" />;
  }
  if (isLoadingError) return <LoadError what="the members" onRetry={() => void refetch()} />;
  if (data.length === 0) {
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
        members={data}
        youId={user?.id}
      />
    </div>
  );
}

function MembersTable({
  workspace,
  members,
  youId,
}: {
  workspace: Workspace;
  members: Member[];
  youId: string | undefined;
}) {
  const actions = useMemberActions(workspace.id);
  const router = useRouter();
  const [removing, setRemoving] = useState<Member | null>(null);
  const manages = can(workspace.role, "manage_members");
  const [find, setFind] = useState("");
  const needle = find.trim().toLowerCase();
  const shown = members.filter((m) => `${m.fullName} ${m.email}`.toLowerCase().includes(needle));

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
    const gone = removing.userId;
    await actions.remove.mutateAsync(gone);
    toast.offer(
      `${memberName(removing)} was removed`,
      "Their access and share links ended. The values they opened still work until you change them.",
      { label: "See what to change", onClick: () => router.push(knownSecretsHref(gone)) },
    );
  };

  return (
    <section aria-labelledby="members-heading" className="border-border rounded-sm border">
      <header className="border-border flex flex-wrap items-baseline justify-between gap-2 border-b px-5 py-4">
        <h2 id="members-heading" className="text-foreground text-[15px] font-semibold">
          Members of {workspace.name}
        </h2>
        <span className="text-faint font-mono text-[13px] tabular-nums">
          {members.length} {members.length === 1 ? "member" : "members"}
        </span>
      </header>
      {members.length > FINDABLE && (
        <div className="border-border border-b px-5 py-3">
          <input
            type="search"
            aria-label="Find a member"
            placeholder="Find by name or email"
            value={find}
            onChange={(e) => setFind(e.target.value)}
            className={`${fieldStyles} max-w-sm`}
          />
        </div>
      )}
      <div>
        {/* On a phone each row is a card. The roles are spelled out because
            a table that isn't displayed as one loses them. */}
        <table role="table" className="block w-full text-left sm:table">
          <thead role="rowgroup" className="sr-only sm:not-sr-only sm:table-header-group">
            <tr role="row" className="border-border bg-panel border-b">
              <th role="columnheader" scope="col" className="microcap px-5 py-3 font-normal">
                Member
              </th>
              <th role="columnheader" scope="col" className="microcap px-5 py-3 font-normal">
                Role
              </th>
              <th role="columnheader" scope="col" className="microcap px-5 py-3 font-normal">
                Joined
              </th>
              {manages && (
                <th role="columnheader" scope="col" className="px-5 py-3">
                  <span className="sr-only">Actions</span>
                </th>
              )}
            </tr>
          </thead>
          <tbody role="rowgroup" className="block sm:table-row-group">
            {shown.map((m) => (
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
      {shown.length === 0 && (
        <p className="text-muted-foreground px-5 py-6 text-[13.5px]">Nobody matches “{find}”.</p>
      )}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={removing ? `Remove ${memberName(removing)} from ${workspace.name}?` : ""}
        description={
          <>
            Their access and share links end. The secrets they made stay, and you can invite them
            again later. They may remember values they opened:{" "}
            <Link
              href={removing ? knownSecretsHref(removing.userId) : "/audit-log/known"}
              className="text-foreground underline underline-offset-4"
            >
              see which
            </Link>
            .
          </>
        }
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
    <tr
      role="row"
      className="border-border-subtle flex flex-wrap items-center gap-x-4 gap-y-2 border-b px-5 py-3.5 last:border-b-0 sm:table-row sm:p-0"
    >
      <td role="cell" className="w-full min-w-0 sm:w-auto sm:px-5 sm:py-3.5">
        <div className="flex items-center gap-2.5">
          <span className="text-foreground truncate text-[14px] font-medium">{name}</span>
          {isYou && (
            <span className="border-sage-line text-sage rounded-sm border px-1.5 py-0.5 font-mono text-[12px] tracking-[0.14em] uppercase tabular-nums">
              you
            </span>
          )}
          {/* Who has two-factor on, for those who manage members (Slice 4.5). */}
          {can(callerRole, "manage_members") && member.twoFactorEnabled && (
            <span
              title="Two-factor authentication is on"
              aria-label="Two-factor authentication on"
              className="border-border text-foreground rounded-sm border px-1.5 py-0.5 font-mono text-[12px] tracking-[0.14em] uppercase tabular-nums"
            >
              2FA
            </span>
          )}
        </div>
        <span className="text-faint mt-0.5 block font-mono text-[13px] break-all tabular-nums">
          {member.email}
        </span>
        {can(callerRole, "manage_vault_access") &&
          (member.role === "member" || member.role === "viewer") && (
            <Link
              href={`/access?userId=${member.userId}`}
              className="text-sage mt-1 mr-3 inline-block text-[13px] underline"
              aria-label={`${name}'s vault access`}
            >
              Vault access
            </Link>
          )}
        {can(callerRole, "view_audit") && !isYou && (
          <Link
            href={knownSecretsHref(member.userId)}
            className="text-sage mt-1 mr-3 inline-block text-[13px] underline"
            aria-label={`Secrets ${name} knows`}
          >
            Secrets they know
          </Link>
        )}
      </td>
      <td role="cell" className="sm:px-5 sm:py-3.5">
        {manageable ? (
          <select
            aria-label={`Role for ${name}`}
            value={member.role}
            disabled={busy}
            onChange={(e) => onRoleChange(e.target.value as WorkspaceRole)}
            className={`${fieldStyles} w-auto! py-1.5!`}
          >
            {ASSIGNABLE_ROLES[callerRole].map((r) => (
              <option key={r} value={r}>
                {ROLE_LABEL[r]}
              </option>
            ))}
          </select>
        ) : (
          <span
            className={`rounded-sm border px-1.5 py-0.5 font-mono text-[12px] font-semibold tabular-nums ${
              member.role === "owner"
                ? "border-sage-line bg-sage-wash text-sage"
                : "border-border text-foreground"
            }`}
          >
            {ROLE_LABEL[member.role]}
          </span>
        )}
      </td>
      <td
        role="cell"
        className="text-muted-foreground font-mono text-[13px] tabular-nums sm:px-5 sm:py-3.5"
      >
        {formatDate(member.joinedAt)}
      </td>
      {showActions && (
        <td role="cell" className="ml-auto text-right sm:px-5 sm:py-3.5">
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
