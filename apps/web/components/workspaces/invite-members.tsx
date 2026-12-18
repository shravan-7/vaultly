"use client";

import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { MailPlus } from "lucide-react";
import {
  ConfirmDialog,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { useMe } from "@/lib/account/hooks";
import { formatDateTime } from "@/lib/format";
import { useInviteActions, useInvites } from "@/lib/workspace/hooks";
import { ASSIGNABLE_ROLES } from "@/lib/workspace/permissions";
import type { Invite, Workspace, WorkspaceRole } from "@/types";

const ROLE_HINT: Record<WorkspaceRole, string> = {
  owner: "",
  admin: "manages members, vaults and the audit log",
  member: "creates, edits and opens secrets",
  viewer: "sees what's stored, never the values",
  reader: "",
};

const schema = z.object({
  email: z.string().trim().min(1, "Email is required").email("Enter a valid email address"),
  role: z.enum(["admin", "member", "viewer"]),
});
type InviteValues = z.infer<typeof schema>;

/**
 * InviteMembers - invite people by email, and the invites still open
 * (Slice 2.5). Shown to roles that manage members; the role picker offers
 * only the roles the caller may grant. Inviting needs a verified email.
 */
export function InviteMembers({ workspace }: { workspace: Workspace }) {
  const { data: me } = useMe();
  const { data: invites = [] } = useInvites(workspace.id, true);
  const actions = useInviteActions(workspace.id);
  const roles = ASSIGNABLE_ROLES[workspace.role];
  const verified = me?.emailVerified ?? false;
  const [canceling, setCanceling] = useState<Invite | null>(null);

  const {
    register,
    handleSubmit,
    reset,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<InviteValues>({
    resolver: zodResolver(schema),
    defaultValues: { email: "", role: roles.includes("member") ? "member" : "viewer" },
  });

  const onInvite = async (values: InviteValues) => {
    try {
      await actions.invite.mutateAsync(values);
      toast.success(
        "Invite sent",
        `${values.email} can join ${workspace.name} for the next 48 hours.`,
      );
      reset({ email: "", role: values.role });
    } catch (err) {
      const code = getErrorCode(err);
      if (code === "conflict" || code === "validation_error") {
        setError("email", { message: getErrorMessage(err) });
      } else {
        toast.error("Couldn't send the invite", getErrorMessage(err));
      }
    }
  };

  const onResend = async (inv: Invite) => {
    try {
      await actions.resend.mutateAsync(inv.id);
      toast.success("Invite sent again", `The earlier link to ${inv.email} no longer works.`);
    } catch (err) {
      toast.error("Couldn't resend the invite", getErrorMessage(err));
    }
  };

  const onCancel = async () => {
    if (!canceling) return;
    await actions.cancel.mutateAsync(canceling.id);
    toast.success("Invite canceled", `The link to ${canceling.email} no longer works.`);
  };

  return (
    <section aria-labelledby="invite-heading" className="border-border rounded-sm border">
      <header className="border-border border-b px-5 py-4">
        <h2 id="invite-heading" className="text-foreground text-[15px] font-semibold">
          Invite people
        </h2>
      </header>

      <form onSubmit={handleSubmit(onInvite)} noValidate className="space-y-3 p-5">
        {!verified && (
          <p role="status" className="text-muted-foreground text-[13px]">
            Verify your email address to invite people.
          </p>
        )}
        <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <div className="min-w-0 flex-1">
            <label htmlFor="invite-email" className={labelStyles}>
              Email
            </label>
            <input
              id="invite-email"
              type="email"
              autoComplete="off"
              placeholder="teammate@example.com"
              disabled={!verified || isSubmitting}
              aria-invalid={errors.email ? true : undefined}
              aria-describedby={errors.email ? "invite-email-error" : undefined}
              {...register("email")}
              className={`${fieldStyles} mt-2`}
            />
          </div>
          <div>
            <label htmlFor="invite-role" className={labelStyles}>
              Role
            </label>
            <select
              id="invite-role"
              disabled={!verified || isSubmitting}
              {...register("role")}
              className={`${fieldStyles} mt-2 w-auto`}
            >
              {roles.map((r) => (
                <option key={r} value={r}>
                  {r[0]?.toUpperCase()}
                  {r.slice(1)}
                </option>
              ))}
            </select>
          </div>
          <button
            type="submit"
            className={buttonStyles.primary}
            disabled={!verified || isSubmitting}
          >
            <MailPlus size={15} strokeWidth={1.75} aria-hidden="true" />
            {isSubmitting ? "Sending…" : "Send invite"}
          </button>
        </div>
        {errors.email && (
          <p id="invite-email-error" role="alert" className={fieldErrorStyles}>
            {errors.email.message}
          </p>
        )}
        <p className="text-faint text-[12.5px]">
          {roles.map((r) => `${r[0]?.toUpperCase()}${r.slice(1)}: ${ROLE_HINT[r]}`).join(" · ")}.
        </p>
      </form>

      {invites.length > 0 && (
        <div className="border-border border-t">
          <h3 className={`${labelStyles} px-5 pt-4`}>Open invites</h3>
          <ul aria-label="Open invites" className="divide-border-subtle divide-y">
            {invites.map((inv) => (
              <li key={inv.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3">
                <div className="min-w-0 flex-1">
                  <p className="text-foreground truncate font-mono text-[13px] tabular-nums">
                    {inv.email}
                  </p>
                  <p className="text-faint font-mono text-[12px] tabular-nums">
                    {inv.role} · by {inv.inviterName} ·{" "}
                    {inv.expired ? "expired" : `expires ${formatDateTime(inv.expiresAt)}`}
                  </p>
                </div>
                {ASSIGNABLE_ROLES[workspace.role].includes(inv.role) ? (
                  <div className="flex gap-1">
                    <button
                      type="button"
                      className={buttonStyles.ghost}
                      disabled={!verified || actions.resend.isPending}
                      onClick={() => void onResend(inv)}
                      aria-label={`Resend the invite to ${inv.email}`}
                    >
                      Resend
                    </button>
                    <button
                      type="button"
                      className={buttonStyles.ghost}
                      onClick={() => setCanceling(inv)}
                      aria-label={`Cancel the invite to ${inv.email}`}
                    >
                      Cancel
                    </button>
                  </div>
                ) : null}
              </li>
            ))}
          </ul>
        </div>
      )}

      <ConfirmDialog
        open={!!canceling}
        onOpenChange={(open) => !open && setCanceling(null)}
        title={`Cancel the invite to ${canceling?.email ?? ""}?`}
        description="The link in their email stops working. You can invite them again later."
        confirmLabel="Cancel invite"
        onConfirm={onCancel}
      />
    </section>
  );
}
