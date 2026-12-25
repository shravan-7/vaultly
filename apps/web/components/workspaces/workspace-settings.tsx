"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "@/lib/zod";
import { Building2 } from "lucide-react";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { formatDate } from "@/lib/format";
import { useTrashDays } from "@/lib/instance";
import { can } from "@/lib/workspace/permissions";
import {
  useCurrentWorkspace,
  useDeleteWorkspace,
  useLeaveWorkspace,
  useRenameWorkspace,
} from "@/lib/workspace/hooks";
import { WORKSPACE_NAME_MAX, type Workspace } from "@/types";
import { IPAllowlistSettings } from "./ip-allowlist";
import { TransferOwnership } from "./transfer-ownership";
import { Loading } from "@/components/app/loading";

const renameSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Name is required")
    .max(WORKSPACE_NAME_MAX, `Name must be at most ${WORKSPACE_NAME_MAX} characters`),
});

type RenameValues = z.infer<typeof renameSchema>;

/**
 * WorkspaceSettings - the current workspace's name, address, and the one
 * action that can't be taken back
 */
export function WorkspaceSettings() {
  const { current, isPending, isLoadingError, refetch } = useCurrentWorkspace();

  if (isPending) {
    return <Loading className="bg-muted h-40 rounded-sm" />;
  }
  if (isLoadingError) return <LoadError what="this workspace" onRetry={() => void refetch()} />;
  if (!current) {
    return (
      <EmptyState
        icon={Building2}
        title="No workspace yet"
        description="Create a workspace first; its settings live here."
        action={
          <Link href="/workspaces?new=1" className={`${buttonStyles.primary}`}>
            Create workspace
          </Link>
        }
      />
    );
  }
  // Keyed so switching workspace resets the form to the new one's name.
  return <WorkspaceSettingsForm key={current.id} workspace={current} />;
}

function WorkspaceSettingsForm({ workspace }: { workspace: Workspace }) {
  const router = useRouter();
  const rename = useRenameWorkspace();
  const remove = useDeleteWorkspace();
  const leave = useLeaveWorkspace();
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const [confirmingLeave, setConfirmingLeave] = useState(false);
  // Everyone but the owner can leave; the owner transfers ownership first.
  const canLeave = workspace.role !== "owner";
  // Renaming and deleting belong to the owner (ADR-042).
  const manage = can(workspace.role, "manage_workspace");

  const {
    register,
    handleSubmit,
    reset,
    setError,
    formState: { errors, isDirty },
  } = useForm<RenameValues>({
    resolver: zodResolver(renameSchema),
    defaultValues: { name: workspace.name },
  });

  // A successful rename refetches the list; re-baseline the form on it.
  useEffect(() => reset({ name: workspace.name }), [workspace.name, reset]);

  const onRename = async ({ name }: RenameValues) => {
    try {
      await rename.mutateAsync({ id: workspace.id, name });
      toast.success("Workspace renamed");
    } catch (err) {
      setError("name", {
        message:
          getErrorCode(err) === "conflict"
            ? "You already have a workspace with this name."
            : getErrorMessage(err),
      });
    }
  };

  const trashDays = useTrashDays();

  const onLeave = async () => {
    await leave.mutateAsync(workspace.id);
    toast.success("You left the workspace", `You no longer have access to ${workspace.name}.`);
    router.push("/workspaces");
    leave.forget(workspace.id);
  };

  const onDelete = async () => {
    await remove.mutateAsync(workspace.id);
    toast.success(
      "Workspace deleted",
      `You can restore ${workspace.name} from the Workspaces page.`,
    );
    router.push("/workspaces");
  };

  return (
    <div className="space-y-8">
      <section aria-labelledby="ws-general" className="border-border bg-card rounded-xl border">
        <header className="border-border border-b px-5 py-4">
          <h2 id="ws-general" className="text-foreground text-[15px] font-semibold">
            General
          </h2>
        </header>
        <form onSubmit={handleSubmit(onRename)} noValidate className="space-y-6 p-5">
          <div>
            <label htmlFor="ws-name" className={labelStyles}>
              Name
            </label>
            <div className="mt-2 flex flex-col gap-3 sm:flex-row">
              <input
                id="ws-name"
                autoComplete="off"
                maxLength={WORKSPACE_NAME_MAX}
                aria-invalid={errors.name ? true : undefined}
                aria-describedby={errors.name ? "ws-name-error" : undefined}
                disabled={rename.isPending}
                readOnly={!manage}
                {...register("name")}
                className={`${fieldStyles} sm:max-w-sm`}
              />
              {manage && (
                <button
                  type="submit"
                  className={buttonStyles.primary}
                  disabled={!isDirty || rename.isPending}
                >
                  {rename.isPending ? "Saving…" : "Save name"}
                </button>
              )}
            </div>
            {errors.name && (
              <p id="ws-name-error" role="alert" className={fieldErrorStyles}>
                {errors.name.message}
              </p>
            )}
          </div>

          <dl className="grid gap-x-8 gap-y-4 sm:grid-cols-3">
            <Detail term="Address" value={workspace.slug} />
            <Detail term="Created" value={formatDate(workspace.createdAt)} />
          </dl>
          <p className="text-faint text-[13px]">
            {manage
              ? "The address is fixed when the workspace is created; renaming doesn't move it."
              : "Only the owner can rename or delete this workspace."}
          </p>
        </form>
      </section>

      {(manage || workspace.role === "admin") && (
        <IPAllowlistSettings workspace={workspace} editable={manage} />
      )}

      {workspace.role === "owner" && <TransferOwnership workspace={workspace} />}

      {manage && (
        <section aria-labelledby="ws-danger" className="border-error/60 rounded-sm border">
          <header className="border-error/40 border-b px-5 py-4">
            <h2 id="ws-danger" className="text-foreground text-[15px] font-semibold">
              Delete workspace
            </h2>
          </header>
          <div className="flex flex-wrap items-center justify-between gap-4 p-5">
            <p className="text-muted-foreground max-w-[52ch] text-[14px] leading-relaxed">
              Deletes <span className="text-foreground font-medium">{workspace.name}</span> with all
              of its vaults ({workspace.vaultCount}) and secrets ({workspace.secretCount}). You lose
              access immediately.
            </p>
            <button
              type="button"
              className={buttonStyles.danger}
              onClick={() => setConfirmingDelete(true)}
            >
              Delete workspace
            </button>
          </div>
        </section>
      )}

      {canLeave && (
        <section aria-labelledby="ws-leave" className="border-border bg-card rounded-xl border">
          <header className="border-border border-b px-5 py-4">
            <h2 id="ws-leave" className="text-foreground text-[15px] font-semibold">
              Leave workspace
            </h2>
          </header>
          <div className="flex flex-wrap items-center justify-between gap-4 p-5">
            <p className="text-muted-foreground max-w-[52ch] text-[14px] leading-relaxed">
              You lose access to{" "}
              <span className="text-foreground font-medium">{workspace.name}</span> at once, and the
              share links you made here are revoked. To come back, someone has to invite you again.
            </p>
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={() => setConfirmingLeave(true)}
            >
              Leave workspace
            </button>
          </div>
        </section>
      )}

      <ConfirmDialog
        open={confirmingLeave}
        onOpenChange={setConfirmingLeave}
        title={`Leave ${workspace.name}?`}
        description="You lose access immediately and your share links here are revoked."
        confirmLabel="Leave workspace"
        onConfirm={onLeave}
      />

      <ConfirmDialog
        open={confirmingDelete}
        onOpenChange={setConfirmingDelete}
        title={`Delete ${workspace.name}?`}
        description={`Its vaults and secrets go with it, and everyone loses access at once. You can restore it for ${trashDays} ${trashDays === 1 ? "day" : "days"}; then its secrets are deleted for good.`}
        confirmLabel="Delete workspace"
        confirmText={workspace.name}
        onConfirm={onDelete}
      />
    </div>
  );
}

function Detail({ term, value }: { term: string; value: string }) {
  return (
    <div>
      <dt className={labelStyles}>{term}</dt>
      <dd className="text-foreground mt-1.5 font-mono text-[13px] tabular-nums">{value}</dd>
    </div>
  );
}
