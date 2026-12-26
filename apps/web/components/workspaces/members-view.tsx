import { useState } from "react";
import { Building2, MailPlus, Users } from "lucide-react";
import { Link } from "@/components/link";
import { useRouter } from "@/lib/navigation";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  buttonStyles,
  fieldStyles,
  toast,
  Person,
  Mark,
} from "@/components/app";
import { useAskedFor } from "@/hooks/use-asked-for";
import { useSession } from "@/lib/auth";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDate, relativeDays } from "@/lib/format";
import { useCurrentWorkspace, useMemberActions, useMembers } from "@/lib/workspace/hooks";
import { ASSIGNABLE_ROLES, can, canManageMember } from "@/lib/workspace/permissions";
import type { Member, Workspace, WorkspaceRole } from "@/types";
import { knownSecretsHref } from "@/components/audit/known-secrets-view";
import { InviteDialog, OpenInvites } from "./invite-members";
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
 * are marked. Owners and admins see when each was last active and in which
 * groups, invite people here (Slice 2.5), and change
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
          <Link href="/workspaces?new=1" className={buttonStyles.primary}>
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
    <div className="space-y-14">
      <MembersTable
        key={`members-${current.id}`}
        workspace={current}
        members={data}
        youId={user?.id}
      />
      {can(current.role, "manage_members") && (
        <OpenInvites key={`invites-${current.id}`} workspace={current} />
      )}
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
  const [withoutTwoFactor, setWithoutTwoFactor] = useState(false);
  const [inviting, setInviting] = useAskedFor("invite");
  const without = members.filter((m) => !m.twoFactorEnabled).length;
  const needle = find.trim().toLowerCase();
  const shown = members.filter(
    (m) =>
      `${m.fullName} ${m.email} ${(m.groups ?? []).join(" ")}`.toLowerCase().includes(needle) &&
      !(withoutTwoFactor && m.twoFactorEnabled),
  );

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
    <section aria-labelledby="members-heading">
      <header className="flex flex-wrap items-center gap-x-4 gap-y-2 pb-4">
        <h2 id="members-heading">Members of {workspace.name}</h2>
        <span className="text-muted-foreground text-sm tabular-nums">
          {members.length} {members.length === 1 ? "member" : "members"}
        </span>
        {manages && (
          <button
            type="button"
            className={`${buttonStyles.primary} ml-auto`}
            onClick={() => setInviting(true)}
          >
            <MailPlus size={17} strokeWidth={1.75} aria-hidden="true" />
            Invite
          </button>
        )}
      </header>
      {manages && inviting && (
        <InviteDialog workspace={workspace} onClose={() => setInviting(false)} />
      )}
      {(members.length > FINDABLE || (manages && without > 0)) && (
        <div className="flex flex-wrap items-center gap-x-6 gap-y-3 pb-4">
          {members.length > FINDABLE && (
            <input
              type="search"
              aria-label="Find a member"
              placeholder={manages ? "Find by name, email or group" : "Find by name or email"}
              value={find}
              onChange={(e) => setFind(e.target.value)}
              className={`${fieldStyles} max-w-sm`}
            />
          )}
          {manages && without > 0 && (
            <label className="text-foreground flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={withoutTwoFactor}
                onChange={(e) => setWithoutTwoFactor(e.target.checked)}
              />
              Without two-factor ({without})
            </label>
          )}
        </div>
      )}
      <div className="border-border bg-card relative overflow-x-auto rounded-xl border">
        {/* On a phone each row is a card. The roles are spelled out because
            a table that isn't displayed as one loses them. */}
        <table role="table" className="block w-full text-left sm:table">
          <thead role="rowgroup" className="sr-only sm:not-sr-only sm:table-header-group">
            <tr role="row" className="bg-muted border-border border-b">
              <th
                role="columnheader"
                scope="col"
                className="text-muted-foreground px-5 py-3 text-sm font-medium"
              >
                Member
              </th>
              <th
                role="columnheader"
                scope="col"
                className="text-muted-foreground px-5 py-3 text-sm font-medium"
              >
                Role
              </th>
              <th
                role="columnheader"
                scope="col"
                className="text-muted-foreground px-5 py-3 text-sm font-medium"
              >
                {manages ? "Last active" : "Joined"}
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
      {shown.length === 0 && <p className="text-muted-foreground py-6 text-sm">Nobody matches.</p>}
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
      className="border-border flex flex-wrap items-center gap-x-4 gap-y-2 border-b px-5 py-3.5 last:border-b-0 sm:table-row sm:p-0"
    >
      <td role="cell" className="w-full min-w-0 sm:w-auto sm:px-5 sm:py-3.5">
        <Person
          name={member.fullName}
          email={member.email}
          marks={
            <>
              {isYou && <Mark tone="brand">You</Mark>}
              {/* Who has two-factor on, for those who manage members (Slice 4.5). */}
              {can(callerRole, "manage_members") && member.twoFactorEnabled && (
                <Mark label="Two-factor authentication on">2FA</Mark>
              )}
            </>
          }
        >
          {member.email}
        </Person>
        {(member.groups?.length ?? 0) > 0 && (
          <p className="text-muted-foreground mt-0.5 pl-12 text-sm">
            In {member.groups?.join(", ")}
          </p>
        )}
        <div className="pl-12">
          {can(callerRole, "manage_vault_access") &&
            (member.role === "member" || member.role === "viewer") && (
              <Link
                href={`/access?userId=${member.userId}`}
                className="text-brand mt-1 mr-3 inline-block text-sm underline"
                aria-label={`${name}'s vault access`}
              >
                Vault access
              </Link>
            )}
          {can(callerRole, "view_audit") && !isYou && (
            <Link
              href={knownSecretsHref(member.userId)}
              className="text-brand mt-1 mr-3 inline-block text-sm underline"
              aria-label={`Secrets they know: ${name}`}
            >
              Secrets they know
            </Link>
          )}
        </div>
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
          <Mark tone={member.role === "owner" ? "brand" : "quiet"}>{ROLE_LABEL[member.role]}</Mark>
        )}
      </td>
      <td
        role="cell"
        className="text-muted-foreground text-sm whitespace-nowrap sm:px-5 sm:py-3.5"
        title={`Joined ${formatDate(member.joinedAt)}`}
      >
        {!showActions ? (
          formatDate(member.joinedAt)
        ) : member.lastActiveAt ? (
          <>
            {/* On a phone there's no heading over it. */}
            <span className="sm:hidden">active </span>
            {relativeDays(member.lastActiveAt)}
          </>
        ) : (
          "not active yet"
        )}
      </td>
      {showActions && (
        <td role="cell" className="ml-auto text-right sm:px-5 sm:py-3.5">
          {manageable && (
            <button
              type="button"
              className={buttonStyles.ghost}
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
