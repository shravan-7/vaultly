"use client";

import { Building2, Users } from "lucide-react";
import Link from "next/link";
import { EmptyState, LoadError, buttonStyles } from "@/components/app";
import { useSession } from "@/lib/auth";
import { formatDate } from "@/lib/format";
import { useCurrentWorkspace, useMembers } from "@/lib/workspace/hooks";
import { can } from "@/lib/workspace/permissions";
import type { Member, WorkspaceRole } from "@/types";
import { InviteMembers } from "./invite-members";

const ROLE_LABEL: Record<WorkspaceRole, string> = {
  owner: "Owner",
  admin: "Admin",
  member: "Member",
  viewer: "Viewer",
};

/**
 * MembersView - who belongs to the current workspace
 *
 * Every live member with their role and when they joined, owner first; you
 * are marked. Owners and admins also invite people here (Slice 2.5);
 * changing roles and removing people arrive with Slice 2.6.
 */
export function MembersView() {
  const { current, isPending: workspacePending } = useCurrentWorkspace();
  const { user } = useSession();
  const { data, isPending, isError, refetch } = useMembers(current?.id);

  if (!workspacePending && !current) {
    return (
      <EmptyState
        icon={Building2}
        title="No workspace yet"
        description="Create a workspace first; its members live here."
        action={
          <Link href="/workspaces?new=1" className={`${buttonStyles.primary} env-no-theme`}>
            Create workspace
          </Link>
        }
      />
    );
  }
  if (workspacePending || isPending) {
    return <div className="bg-env-cream-faint h-40 animate-pulse rounded-sm" aria-busy="true" />;
  }
  if (isError) return <LoadError what="the members" onRetry={() => void refetch()} />;
  if (data.members.length === 0) {
    return (
      <EmptyState icon={Users} title="No members" description="Nobody is in this workspace." />
    );
  }

  return (
    <div className="space-y-8">
      {current && can(current.role, "manage_members") && (
        <InviteMembers key={current.id} workspace={current} />
      )}
      <section aria-labelledby="members-heading" className="border-env-line rounded-sm border">
        <header className="border-env-line flex flex-wrap items-baseline justify-between gap-2 border-b px-5 py-4">
          <h2 id="members-heading" className="text-env-cream text-[15px] font-semibold">
            Members of {current?.name}
          </h2>
          <span className="env-num text-env-cream-dim text-[12px]">
            {data.meta.total} {data.meta.total === 1 ? "member" : "members"}
          </span>
        </header>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[520px] text-left">
            <thead>
              <tr className="border-env-line bg-env-ink-2 border-b">
                <th scope="col" className="env-label px-5 py-3 font-normal">
                  Member
                </th>
                <th scope="col" className="env-label px-5 py-3 font-normal">
                  Role
                </th>
                <th scope="col" className="env-label px-5 py-3 font-normal">
                  Joined
                </th>
              </tr>
            </thead>
            <tbody>
              {data.members.map((m) => (
                <MemberRow key={m.userId} member={m} isYou={m.userId === user?.id} />
              ))}
            </tbody>
          </table>
        </div>
        {data.meta.total > data.members.length && (
          <p className="env-num text-env-cream-dim border-env-line border-t px-5 py-3 text-[12px]">
            Showing {data.members.length} of {data.meta.total} members.
          </p>
        )}
      </section>
    </div>
  );
}

function MemberRow({ member, isYou }: { member: Member; isYou: boolean }) {
  return (
    <tr className="border-env-line-soft border-b last:border-b-0">
      <td className="px-5 py-3.5">
        <div className="flex items-center gap-2.5">
          <span className="text-env-cream truncate text-[14px] font-medium">
            {member.fullName || member.email}
          </span>
          {isYou && (
            <span className="env-num border-env-indigo-line text-env-indigo-bright rounded-sm border px-1.5 py-0.5 text-[10px] tracking-[0.14em] uppercase">
              you
            </span>
          )}
        </div>
        <span className="env-num text-env-cream-dim mt-0.5 block text-[11.5px]">
          {member.email}
        </span>
      </td>
      <td className="px-5 py-3.5">
        <span
          className={`env-num rounded-sm border px-1.5 py-0.5 text-[11px] font-semibold ${
            member.role === "owner"
              ? "border-env-indigo-line bg-env-indigo-wash text-env-indigo-bright"
              : "border-env-line text-env-cream-strong"
          }`}
        >
          {ROLE_LABEL[member.role]}
        </span>
      </td>
      <td className="env-num text-env-cream-mid px-5 py-3.5 text-[12.5px]">
        {formatDate(member.joinedAt)}
      </td>
    </tr>
  );
}
