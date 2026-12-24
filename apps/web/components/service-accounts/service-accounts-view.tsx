"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Bot } from "lucide-react";
import {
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
import { useServiceAccountActions, useServiceAccounts } from "@/lib/service-accounts/hooks";
import type { ServiceAccount, ServiceAccountRole } from "@/types";
import { Loading } from "@/components/app/loading";

const SERVICE_ACCOUNT_NAME_MAX = 100;

export const SA_ROLE_LABEL: Record<ServiceAccountRole, string> = {
  member: "Member",
  reader: "Reader",
};

export const SA_ROLE_HINT: Record<ServiceAccountRole, string> = {
  member: "reads and writes secrets in the vaults it's granted",
  reader: "reads secrets in the vaults it's granted, changes nothing",
};

const MANAGERS = "admins and the owner";

/**
 * ServiceAccountsView - the workspace's non-person members (Slice 8.1)
 *
 * Scripts, CI jobs and servers read secrets with a service account's token
 * instead of a person's session. Each is a member or a reader in the vaults
 * it is granted. Owners and admins create them here; each one's page holds
 * its tokens.
 */
export function ServiceAccountsView() {
  return (
    <RequirePermission permission="manage_members" what="Service accounts" who={MANAGERS}>
      <ServiceAccounts />
    </RequirePermission>
  );
}

function ServiceAccounts() {
  const { data, isPending, isLoadingError, refetch } = useServiceAccounts();
  const [creating, setCreating] = useState(false);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <p className="text-muted-foreground max-w-xl text-[13.5px] leading-relaxed">
          For scripts, CI jobs and servers: each reads only the vaults you grant it, with its own
          tokens, and everything it does is in the audit log under its name.
        </p>
        <button type="button" className={buttonStyles.primary} onClick={() => setCreating(true)}>
          New service account
        </button>
      </div>

      {isPending ? (
        <Loading className="bg-muted h-40 rounded-sm" />
      ) : isLoadingError ? (
        <LoadError what="the service accounts" onRetry={() => void refetch()} />
      ) : data.length === 0 ? (
        <EmptyState
          icon={Bot}
          title="No service accounts"
          description="Create one for each job or server that needs secrets, then grant it vaults."
        />
      ) : (
        <AccountsTable accounts={data} />
      )}

      <CreateServiceAccountDialog open={creating} onOpenChange={setCreating} />
    </div>
  );
}

function AccountsTable({ accounts }: { accounts: ServiceAccount[] }) {
  return (
    <section aria-labelledby="sa-heading" className="border-border rounded-sm border">
      <header className="border-border flex items-baseline justify-between gap-2 border-b px-5 py-4">
        <h2 id="sa-heading" className="text-foreground text-[15px] font-semibold">
          Service accounts
        </h2>
        <span className="text-faint font-mono text-[13px] tabular-nums">{accounts.length}</span>
      </header>
      <div
        role="region"
        aria-label="Service accounts, scrolls sideways"
        tabIndex={0}
        className="overflow-x-auto"
      >
        <table className="w-full min-w-[560px] text-left">
          <thead>
            <tr className="border-border bg-panel border-b">
              <th scope="col" className="microcap px-5 py-3 font-normal">
                Name
              </th>
              <th scope="col" className="microcap px-5 py-3 font-normal">
                Role
              </th>
              <th scope="col" className="microcap px-5 py-3 font-normal">
                Vaults
              </th>
              <th scope="col" className="microcap px-5 py-3 font-normal">
                Tokens
              </th>
              <th scope="col" className="microcap px-5 py-3 font-normal">
                Last used
              </th>
            </tr>
          </thead>
          <tbody>
            {accounts.map((sa) => (
              <tr key={sa.id} className="border-border-subtle border-b last:border-b-0">
                <td className="px-5 py-3.5">
                  <Link
                    href={`/settings/service-accounts/${sa.id}`}
                    className="text-foreground text-[14px] font-medium hover:underline"
                  >
                    {sa.name}
                  </Link>
                  <span className="text-faint mt-0.5 block font-mono text-[13px] tabular-nums">
                    Created {formatDate(sa.createdAt)}
                    {sa.createdByName ? ` by ${sa.createdByName}` : ""}
                  </span>
                </td>
                <td className="px-5 py-3.5">
                  <span className="border-border text-foreground rounded-sm border px-1.5 py-0.5 font-mono text-[12px] font-semibold tabular-nums">
                    {SA_ROLE_LABEL[sa.role]}
                  </span>
                </td>
                <td className="text-muted-foreground px-5 py-3.5 font-mono text-[13px] tabular-nums">
                  {sa.vaultGrants}
                </td>
                <td className="text-muted-foreground px-5 py-3.5 font-mono text-[13px] tabular-nums">
                  {sa.liveTokens}
                </td>
                <td className="text-muted-foreground px-5 py-3.5 font-mono text-[13px] tabular-nums">
                  {sa.lastUsedAt ? formatDateTime(sa.lastUsedAt) : "never"}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

const createSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Name is required")
    .max(SERVICE_ACCOUNT_NAME_MAX, `Name must be at most ${SERVICE_ACCOUNT_NAME_MAX} characters`),
  role: z.enum(["member", "reader"]),
});

type CreateValues = z.infer<typeof createSchema>;

function CreateServiceAccountDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const router = useRouter();
  const { create } = useServiceAccountActions();
  const {
    register,
    handleSubmit,
    reset,
    setError,
    control,
    formState: { errors },
  } = useForm<CreateValues>({
    resolver: zodResolver(createSchema),
    defaultValues: { name: "", role: "reader" },
  });
  const role = useWatch({ control, name: "role" });

  const close = (next: boolean) => {
    if (create.isPending) return;
    if (!next) reset();
    onOpenChange(next);
  };

  const onSubmit = async (values: CreateValues) => {
    try {
      const sa = await create.mutateAsync(values);
      toast.success(`${sa.name} created`, "Grant it vaults, then create a token.");
      reset();
      onOpenChange(false);
      router.push(`/settings/service-accounts/${sa.id}`);
    } catch (err) {
      setError("name", {
        message:
          getErrorCode(err) === "conflict"
            ? "A service account with this name already exists."
            : getErrorMessage(err),
      });
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={close}
      title="New service account"
      description="It starts with no vaults and no tokens."
    >
      <form onSubmit={handleSubmit(onSubmit)} noValidate className="space-y-5">
        <div>
          <label htmlFor="sa-name" className={labelStyles}>
            Name
          </label>
          <input
            id="sa-name"
            autoComplete="off"
            autoFocus
            maxLength={SERVICE_ACCOUNT_NAME_MAX}
            placeholder="CI deploy"
            aria-invalid={errors.name ? true : undefined}
            aria-describedby={errors.name ? "sa-name-error" : undefined}
            disabled={create.isPending}
            {...register("name")}
            className={`${fieldStyles} mt-2`}
          />
          {errors.name && (
            <p id="sa-name-error" role="alert" className={fieldErrorStyles}>
              {errors.name.message}
            </p>
          )}
        </div>
        <div>
          <label htmlFor="sa-role" className={labelStyles}>
            Role
          </label>
          <select
            id="sa-role"
            disabled={create.isPending}
            {...register("role")}
            className={`${fieldStyles} mt-2`}
          >
            <option value="reader">Reader</option>
            <option value="member">Member</option>
          </select>
          <p className="text-muted-foreground mt-1.5 text-[13px]">
            {SA_ROLE_LABEL[role]}: {SA_ROLE_HINT[role]}.
          </p>
        </div>
        <div className="flex justify-end gap-2">
          <button type="button" className={buttonStyles.ghost} onClick={() => close(false)}>
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary} disabled={create.isPending}>
            {create.isPending ? "Creating…" : "Create"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
