"use client";

import Link from "next/link";
import { KeyRound } from "lucide-react";
import { EmptyState, LoadError, buttonStyles } from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { getErrorCode } from "@/lib/api-errors";
import { useVault } from "@/lib/vaults/hooks";
import type { Vault } from "@/types";

/**
 * VaultLoader - resolve a vault in the current workspace, then render
 *
 * Handles the no-workspace, loading, not-found (deleted, or another
 * workspace's) and failed states once for every page under /vaults/[id].
 */
export function VaultLoader({
  vaultId,
  children,
}: {
  vaultId: string;
  children: (vault: Vault) => React.ReactNode;
}) {
  return <WorkspaceGate>{() => <LoadVault vaultId={vaultId}>{children}</LoadVault>}</WorkspaceGate>;
}

function LoadVault({
  vaultId,
  children,
}: {
  vaultId: string;
  children: (vault: Vault) => React.ReactNode;
}) {
  const { data: vault, isPending, isError, error, refetch } = useVault(vaultId);
  if (isPending) {
    return <div className="bg-env-cream-faint h-28 animate-pulse rounded-sm" aria-busy="true" />;
  }
  if (isError) {
    if (getErrorCode(error) === "not_found") {
      return (
        <EmptyState
          icon={KeyRound}
          title="Vault not found"
          description="It may have been deleted, or it belongs to another workspace."
          action={
            <Link href="/vaults" className={`${buttonStyles.outline} env-no-theme`}>
              Back to vaults
            </Link>
          }
        />
      );
    }
    return <LoadError what="this vault" onRetry={() => void refetch()} />;
  }
  return <>{children(vault)}</>;
}
