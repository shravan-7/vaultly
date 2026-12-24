"use client";

import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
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
import { useAllVaults } from "@/lib/vaults/hooks";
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

/** How long the vaults stay open, in days from joining. */
const ACCESS_DAYS = [
  { value: "7", label: "7 days" },
  { value: "30", label: "30 days" },
  { value: "90", label: "90 days" },
  { value: "", label: "Permanent" },
];

const schema = z.object({
  email: z.string().trim().min(1, "Email is required").email("Enter a valid email address"),
  role: z.enum(["admin", "member", "viewer"]),
  vaultIds: z.array(z.string()).max(50, "Choose at most 50 vaults"),
  accessDays: z.string(),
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
    control,
    handleSubmit,
    reset,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<InviteValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      email: "",
      role: roles.includes("member") ? "member" : "viewer",
      vaultIds: [],
      accessDays: "7",
    },
  });
  const role = useWatch({ control, name: "role" });
  const chosen = useWatch({ control, name: "vaultIds" });
  const { data: vaults = [] } = useAllVaults();

  const onInvite = async (values: InviteValues) => {
    try {
      // An admin opens every vault: what was ticked before no longer counts.
      const vaultIds = values.role === "admin" ? [] : values.vaultIds;
      await actions.invite.mutateAsync({
        email: values.email,
        role: values.role,
        vaultIds,
        accessDays: vaultIds.length > 0 && values.accessDays ? Number(values.accessDays) : null,
      });
      toast.success(
        "Invite sent",
        `${values.email} can join ${workspace.name} for the next 48 hours.`,
      );
      reset({ ...values, email: "", vaultIds: [] });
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
    <section aria-labelledby="invite-heading" className="border-border bg-card rounded-xl border">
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
              className={`${fieldStyles} mt-2 w-auto!`}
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
        {role !== "admin" && vaults.length > 0 && (
          <fieldset disabled={!verified || isSubmitting} className="pt-2">
            <legend className={labelStyles}>Vaults they can open when they join</legend>
            <div className="border-border mt-2 grid max-h-52 gap-x-6 overflow-y-auto rounded-sm border px-4 py-2 sm:grid-cols-2">
              {vaults.map((v) => (
                <label
                  key={v.id}
                  className="text-foreground flex min-w-0 items-center gap-2.5 py-1.5 text-[13.5px]"
                >
                  <input
                    type="checkbox"
                    value={v.id}
                    {...register("vaultIds")}
                    className="accent-foreground size-4 shrink-0"
                  />
                  <span className="truncate">{v.name}</span>
                </label>
              ))}
            </div>
            {errors.vaultIds && (
              <p role="alert" className={fieldErrorStyles}>
                {errors.vaultIds.message}
              </p>
            )}
            {chosen.length > 0 && (
              <label className="text-muted-foreground mt-3 flex items-center gap-3 text-[13px]">
                Access lasts
                <select {...register("accessDays")} className={`${fieldStyles} w-auto! py-1.5!`}>
                  {ACCESS_DAYS.map((d) => (
                    <option key={d.value} value={d.value}>
                      {d.label}
                    </option>
                  ))}
                </select>
              </label>
            )}
          </fieldset>
        )}
        <p className="text-faint text-[13px]">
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
                  <p className="text-faint font-mono text-[13px] tabular-nums">
                    {inv.role} · by {inv.inviterName} ·{" "}
                    {inv.expired ? "expired" : `expires ${formatDateTime(inv.expiresAt)}`}
                  </p>
                  {inv.vaults.length > 0 && (
                    <p className="text-muted-foreground text-[13px]">
                      Opens {inv.vaults.map((v) => v.name).join(", ")}
                      {inv.accessDays && ` for ${inv.accessDays} days`}
                    </p>
                  )}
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
