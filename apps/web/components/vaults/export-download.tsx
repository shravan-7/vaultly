"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { ArrowLeft, Download } from "lucide-react";
import { LoadError, PageHeader, buttonStyles, toast } from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { downloadExport, useVaultExports } from "@/lib/exports/hooks";
import { formatDateTime } from "@/lib/format";
import { useCurrentWorkspace, useWorkspaces } from "@/lib/workspace/hooks";
import { useWorkspaceStore } from "@/lib/workspace/store";

/**
 * ExportDownload - one export, from its email (Slice 6.6)
 *
 * The email links here, not to the file: the download needs you signed in,
 * and gets a fresh link valid for an hour. The link names the workspace,
 * which becomes the current one.
 */
export function ExportDownload({
  vaultId,
  exportId,
  workspaceId,
}: {
  vaultId: string;
  exportId: string;
  workspaceId?: string | undefined;
}) {
  const setWorkspace = useWorkspaceStore((s) => s.setWorkspace);
  const { current } = useCurrentWorkspace();
  const workspaces = useWorkspaces();
  // Only a workspace you belong to is switched to; any other id in the link
  // shows "not available" rather than changing your choice.
  const member = !workspaceId || (workspaces.data?.some((w) => w.id === workspaceId) ?? false);
  useEffect(() => {
    if (workspaceId && member && current && current.id !== workspaceId) setWorkspace(workspaceId);
  }, [workspaceId, member, current, setWorkspace]);

  const ready = member && (!workspaceId || current?.id === workspaceId);
  const notMember = !!workspaceId && !!workspaces.data && !member;
  const exports = useVaultExports(vaultId, ready);
  const item = exports.data?.find((e) => e.id === exportId);
  const [busy, setBusy] = useState(false);

  const onDownload = async () => {
    setBusy(true);
    try {
      await downloadExport(vaultId, exportId);
    } catch (err) {
      toast.error("Couldn't download the export", getErrorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="mx-auto max-w-2xl">
      <Link
        href={`/vaults/${vaultId}`}
        className="env-no-theme text-env-cream-mid hover:text-env-cream mb-6 inline-flex items-center gap-1.5 text-[13px] transition-colors"
      >
        <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
        Back to the vault
      </Link>
      <PageHeader title="Vault export" />
      <div className="mt-6 text-[14px]">
        {notMember ? (
          <p className="text-env-cream-mid">
            This export isn&apos;t available. Exports are deleted after 7 days, and only the person
            who asked for one can download it.
          </p>
        ) : exports.isError ? (
          <LoadError what="the export" onRetry={() => void exports.refetch()} />
        ) : !exports.data ? (
          <p className="text-env-cream-mid">Loading…</p>
        ) : !item ? (
          <p className="text-env-cream-mid">
            This export isn&apos;t available. Exports are deleted after 7 days, and only the person
            who asked for one can download it.
          </p>
        ) : item.status === "pending" ? (
          <p className="text-env-cream-mid">
            Still being prepared. This page updates when it&apos;s ready.
          </p>
        ) : item.status === "failed" ? (
          <p className="text-env-cream-mid">
            This export couldn&apos;t be prepared. Start a new one from the vault.
          </p>
        ) : (
          <div className="space-y-4">
            <p className="text-env-cream">
              {item.format === "zip"
                ? "An encrypted ZIP of every secret. Its password is in a separate email."
                : "A .env file of the API keys and environment files, in plain text."}
            </p>
            <p className="env-num text-env-cream-mid text-[12.5px]">
              {item.secretCount} secrets · {item.fileName} · deleted{" "}
              {formatDateTime(item.expiresAt)}
            </p>
            <button
              type="button"
              className={buttonStyles.primary}
              onClick={onDownload}
              disabled={busy}
            >
              <Download size={14} strokeWidth={1.75} aria-hidden="true" />
              Download
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
