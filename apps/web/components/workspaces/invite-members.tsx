"use client";

import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "@/lib/zod";
import { MailPlus } from "lucide-react";
import {
  ConfirmDialog,
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { useMe } from "@/lib/account/hooks";
import { formatDateTime } from "@/lib/format";
import { useAllVaults } from "@/lib/vaults/hooks";
import { useInviteActions, useInvites } from "@/lib/workspace/hooks";
import { ASSIGNABLE_ROLES } from "@/lib/workspace/permissions";
import type { Invite, Workspace, WorkspaceRole } from "@/types";

const ROLE_HINT: Record<WorkspaceRole, string> = {
  owner: "",
  admin: "Opens every vault, and manages members, vaults and the audit log.",
  member: "Creates, edits and opens secrets in the vaults they're given.",
  viewer: "Sees what's stored in the vaults they're given, never the values.",
  reader: "",
};

/** How long the vaults stay open, in days from joining. */
const ACCESS_DAYS = [
  { value: "7", label: "7 days" },
  { value: "30", label: "30 days" },
  { value: "90", label: "90 days" },
  { value: "", label: "Permanent" },
];

/** The most addresses one go takes; the API sends a workspace only so many an hour. */
const MOST = 20;

/** The addresses in what was typed or pasted, each once. */
export const addressesIn = (typed: string): string[] => [
  ...new Set(
    typed
      .split(/[\s,;]+/)
      .map((a) => a.trim().toLowerCase())
      .filter(Boolean),
  ),
];

const schema = z.object({
  emails: z.string().superRefine((typed, ctx) => {
    const all = addressesIn(typed);
    const wrong = all.filter((a) => !z.string().email().safeParse(a).success);
    const message =
      all.length === 0
        ? "Enter an email address"
        : wrong.length > 0
          ? `Not an email address: ${wrong.join(", ")}`
          : all.length > MOST
            ? `Up to ${MOST} at a time`
            : null;
    if (message) ctx.addIssue({ code: "custom", message });
  }),
  role: z.enum(["admin", "member", "viewer"]),
  vaultIds: z.array(z.string()).max(50, "Choose at most 50 vaults"),
  accessDays: z.string(),
});
type InviteValues = z.infer<typeof schema>;

/**
 * InviteDialog - invite people by email, one or several at once (Slice 2.5)
 *
 * They all get the same role and vaults. The role picker offers only the
 * roles the caller may grant. Inviting needs a verified email.
 */
export function InviteDialog({
  workspace,
  onClose,
}: {
  workspace: Workspace;
  onClose: () => void;
}) {
  const { data: me } = useMe();
  const actions = useInviteActions(workspace.id);
  const roles = ASSIGNABLE_ROLES[workspace.role];
  const verified = me?.emailVerified ?? false;

  const {
    register,
    control,
    handleSubmit,
    setError,
    setValue,
    formState: { errors, isSubmitting },
  } = useForm<InviteValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      emails: "",
      role: roles.includes("member") ? "member" : "viewer",
      vaultIds: [],
      accessDays: "7",
    },
  });
  const role = useWatch({ control, name: "role" });
  const chosen = useWatch({ control, name: "vaultIds" });
  const { data: vaults = [] } = useAllVaults();

  const onInvite = async (values: InviteValues) => {
    // An admin opens every vault: what was ticked before no longer counts.
    const vaultIds = values.role === "admin" ? [] : values.vaultIds;
    const all = addressesIn(values.emails);
    const failed: { email: string; why: string }[] = [];
    for (const email of all) {
      try {
        await actions.invite.mutateAsync({
          email,
          role: values.role,
          vaultIds,
          accessDays: vaultIds.length > 0 && values.accessDays ? Number(values.accessDays) : null,
        });
      } catch (err) {
        failed.push({ email, why: getErrorMessage(err) });
      }
    }
    const sent = all.length - failed.length;
    if (sent > 0) {
      toast.success(
        sent === 1 ? "Invite sent" : `${sent} invites sent`,
        `${sent === 1 ? all.find((a) => !failed.some((f) => f.email === a)) : "They"} can join ${workspace.name} for the next 48 hours.`,
      );
    }
    if (failed.length === 0) return onClose();
    // Those that went out are done: only the rest stay, each with its reason.
    setValue("emails", failed.map((f) => f.email).join("\n"));
    setError("emails", { message: failed.map((f) => `${f.email}: ${f.why}`).join("\n") });
  };

  return (
    <Modal
      open
      onOpenChange={(open) => !open && !isSubmitting && onClose()}
      title={`Invite people to ${workspace.name}`}
      description="Each gets an email with a link of their own."
    >
      <form onSubmit={handleSubmit(onInvite)} noValidate className="space-y-5">
        {!verified && (
          <p role="status" className="text-muted-foreground text-[13px]">
            Verify your email address to invite people.
          </p>
        )}
        <div>
          <label htmlFor="invite-emails" className={labelStyles}>
            Email addresses
          </label>
          <textarea
            id="invite-emails"
            rows={3}
            autoComplete="off"
            spellCheck={false}
            placeholder={"ada@example.com\njonas@example.com"}
            disabled={!verified || isSubmitting}
            aria-invalid={errors.emails ? true : undefined}
            aria-describedby={errors.emails ? "invite-emails-error" : "invite-emails-hint"}
            {...register("emails")}
            className={`${fieldStyles} mt-2`}
          />
          {errors.emails ? (
            <p
              id="invite-emails-error"
              role="alert"
              className={`${fieldErrorStyles} break-words whitespace-pre-line`}
            >
              {errors.emails.message}
            </p>
          ) : (
            <p id="invite-emails-hint" className="text-muted-foreground mt-1.5 text-[13px]">
              One, or several with a comma or a new line between them.
            </p>
          )}
        </div>
        <div>
          <label htmlFor="invite-role" className={labelStyles}>
            Role
          </label>
          <select
            id="invite-role"
            disabled={!verified || isSubmitting}
            aria-describedby="invite-role-hint"
            {...register("role")}
            className={`${fieldStyles} mt-2`}
          >
            {roles.map((r) => (
              <option key={r} value={r}>
                {r[0]?.toUpperCase()}
                {r.slice(1)}
              </option>
            ))}
          </select>
          <p id="invite-role-hint" className="text-muted-foreground mt-1.5 text-[13px]">
            {ROLE_HINT[role]}
          </p>
        </div>
        {role !== "admin" && vaults.length > 0 && (
          <fieldset disabled={!verified || isSubmitting}>
            <legend className={labelStyles}>Vaults they can open when they join</legend>
            <div className="border-border mt-2 grid max-h-52 gap-x-6 overflow-y-auto rounded-lg border px-4 py-2 sm:grid-cols-2">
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
        <div className="flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.outline}
            disabled={isSubmitting}
            onClick={onClose}
          >
            Cancel
          </button>
          <button
            type="submit"
            className={buttonStyles.primary}
            disabled={!verified || isSubmitting}
          >
            <MailPlus size={15} strokeWidth={1.75} aria-hidden="true" />
            {isSubmitting ? "Sending…" : "Send invite"}
          </button>
        </div>
      </form>
    </Modal>
  );
}

/** OpenInvites - who was invited and hasn't joined; nothing when there's nobody. */
export function OpenInvites({ workspace }: { workspace: Workspace }) {
  const { data: me } = useMe();
  const verified = me?.emailVerified ?? false;
  const { data: invites = [] } = useInvites(workspace.id, true);
  const actions = useInviteActions(workspace.id);
  const [canceling, setCanceling] = useState<Invite | null>(null);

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

  if (invites.length === 0) return null;
  return (
    <section aria-labelledby="open-invites" className="border-border bg-card rounded-xl border">
      <header className="border-border flex items-baseline justify-between gap-2 border-b px-5 py-4">
        <h2 id="open-invites" className="text-foreground text-[15px] font-semibold">
          Open invites
        </h2>
        <span className="text-faint text-[13px] tabular-nums">{invites.length}</span>
      </header>
      <ul aria-label="Open invites" className="divide-border-subtle divide-y">
        {invites.map((inv) => (
          <li key={inv.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3">
            <div className="min-w-0 flex-1">
              <p className="text-foreground truncate text-[14px] font-medium">{inv.email}</p>
              <p className="text-muted-foreground text-[13px]">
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
