"use client";

import { ArrowRight } from "lucide-react";
import { useState } from "react";
import Link from "next/link";
import {
  LoadError,
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { useAdmins, useTransferOwnership } from "@/lib/workspace/hooks";
import type { Member, Workspace } from "@/types";
import { Loading } from "@/components/app/loading";

const memberName = (m: Member) => m.fullName || m.email;

/**
 * TransferOwnership - the owner hands the workspace to one of its admins
 * (Slice 2.7). The admin becomes the owner and the owner becomes an admin.
 * Confirming takes the workspace's name typed out and the owner's password,
 * since it gives away full control.
 */
export function TransferOwnership({ workspace }: { workspace: Workspace }) {
  const admins = useAdmins(workspace.id, true);
  const [targetId, setTargetId] = useState("");
  const [confirming, setConfirming] = useState(false);
  const list = admins.data ?? [];
  const target = list.find((m) => m.userId === targetId) ?? list[0];

  return (
    <section aria-labelledby="ws-transfer" className="border-border bg-card rounded-xl border">
      <header className="border-border border-b px-5 py-4">
        <h2 id="ws-transfer" className="text-foreground text-[15px] font-semibold">
          Transfer ownership
        </h2>
      </header>
      <div className="space-y-4 p-5">
        <p className="text-muted-foreground max-w-[60ch] text-[14px] leading-relaxed">
          Hand <span className="text-foreground font-medium">{workspace.name}</span> to one of its
          admins. They become the owner, with control of the workspace; you become an admin.
        </p>
        {admins.isPending ? (
          <Loading className="bg-muted h-10 rounded-sm" />
        ) : admins.isLoadingError ? (
          <LoadError what="the admins" onRetry={() => void admins.refetch()} />
        ) : list.length === 0 ? (
          <p className="text-faint text-[13px]">
            Ownership can only go to an admin. Make someone an admin in{" "}
            <Link
              href="/settings/members"
              className="text-sage inline-flex items-baseline gap-1 underline"
            >
              Settings
              <ArrowRight
                size={11}
                strokeWidth={1.75}
                aria-hidden="true"
                className="relative top-[1px]"
              />
              Members
            </Link>{" "}
            first.
          </p>
        ) : (
          <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
            <div>
              <label htmlFor="transfer-to" className={labelStyles}>
                New owner
              </label>
              <select
                id="transfer-to"
                value={target?.userId ?? ""}
                onChange={(e) => setTargetId(e.target.value)}
                className={`${fieldStyles} mt-2 w-auto!`}
              >
                {list.map((m) => (
                  <option key={m.userId} value={m.userId}>
                    {memberName(m)} ({m.email})
                  </option>
                ))}
              </select>
            </div>
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={() => setConfirming(true)}
            >
              Transfer ownership
            </button>
          </div>
        )}
      </div>
      {target && (
        <TransferDialog
          key={target.userId}
          open={confirming}
          onOpenChange={setConfirming}
          workspace={workspace}
          target={target}
        />
      )}
    </section>
  );
}

function TransferDialog({
  open,
  onOpenChange,
  workspace,
  target,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  workspace: Workspace;
  target: Member;
}) {
  const transfer = useTransferOwnership(workspace.id);
  const [typed, setTyped] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const armed = typed === workspace.name && password.length > 0 && !transfer.isPending;

  const close = (next: boolean) => {
    if (transfer.isPending) return;
    if (!next) {
      setTyped("");
      setPassword("");
      setError(null);
    }
    onOpenChange(next);
  };

  const submit = async () => {
    setError(null);
    try {
      await transfer.mutateAsync({ userId: target.userId, password });
      toast.success(
        `${memberName(target)} now owns ${workspace.name}`,
        "You're an admin of this workspace now.",
      );
      setTyped("");
      setPassword("");
      onOpenChange(false);
    } catch (err) {
      setPassword("");
      setError(
        getErrorCode(err) === "name_conflict"
          ? `${memberName(target)} already has a workspace named ${workspace.name}. Rename this one first, then transfer it.`
          : getErrorMessage(err),
      );
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={close}
      title={`Transfer ownership of ${workspace.name} to ${memberName(target)}?`}
      description="You'll become an admin. Only the new owner can give it back."
      width="sm"
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (armed) void submit();
        }}
        className="space-y-4"
      >
        <div>
          <label htmlFor="transfer-confirm" className={labelStyles}>
            Type{" "}
            <span className="text-foreground tracking-normal normal-case">{workspace.name}</span> to
            confirm
          </label>
          <input
            id="transfer-confirm"
            autoComplete="off"
            spellCheck={false}
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
            disabled={transfer.isPending}
            className={`${fieldStyles} mt-2`}
          />
        </div>
        <div>
          <label htmlFor="transfer-password" className={labelStyles}>
            Your password
          </label>
          <input
            id="transfer-password"
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            disabled={transfer.isPending}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? "transfer-error" : undefined}
            className={`${fieldStyles} mt-2`}
          />
        </div>
        {error && (
          <p id="transfer-error" role="alert" className={fieldErrorStyles}>
            {error}
          </p>
        )}
        <div className="mt-6 flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => close(false)}
            disabled={transfer.isPending}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.danger} disabled={!armed}>
            {transfer.isPending ? "Transferring…" : "Transfer ownership"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
