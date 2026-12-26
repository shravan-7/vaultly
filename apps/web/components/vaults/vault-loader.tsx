import { useCallback, useState } from "react";
import { Link } from "@/components/link";
import { KeyRound, Lock } from "lucide-react";
import { RequestAccess } from "@/components/access/request-access";
import { EmptyState, LoadError, buttonStyles } from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { useDocumentTitle } from "@/hooks/use-document-title";
import { useAtExpiry } from "@/lib/access/expiry";
import { getErrorCode } from "@/lib/api-errors";
import { useVault } from "@/lib/vaults/hooks";
import type { Vault } from "@/types";
import { Loading } from "@/components/app/loading";

/**
 * VaultLoader - resolve a vault in the current workspace, then render
 *
 * Handles the no-workspace, loading, not-found (deleted, or another
 * workspace's), locked (no access, Slice 3.1) and failed states once for
 * every page under /vaults/[id]. A page left open when access ends finds
 * out on its next request (the API's vault_access_denied refreshes the
 * vault) and says so here, instead of failing piecemeal.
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
  const { data: vault, isPending, isError, isLoadingError, error, refetch } = useVault(vaultId);
  // An open vault's page names its own tab.
  useDocumentTitle(vault?.access === "none" ? vault.name : undefined);
  // Whether this page has shown the vault open, so losing access reads as
  // "no longer" rather than "never".
  const [openedId, setOpenedId] = useState<string | null>(null);
  if (vault && vault.access !== "none" && openedId !== vault.id) setOpenedId(vault.id);
  const hadAccess = openedId === vaultId;
  // A time-limited grant (Slice 3.3): re-check just after it ends, so the
  // page locks itself instead of waiting for the next click.
  const recheck = useCallback(() => void refetch(), [refetch]);
  useAtExpiry(vault?.access === "granted" ? vault.accessExpiresAt : null, recheck);
  if (isPending) {
    return <Loading className="bg-muted h-28 rounded-sm" />;
  }
  if (isError && getErrorCode(error) === "not_found") {
    return (
      <EmptyState
        headingLevel={1}
        icon={KeyRound}
        title="Vault not found"
        description="It may have been deleted, or it belongs to another workspace."
        action={
          <Link href="/vaults" className={buttonStyles.outline}>
            Back to vaults
          </Link>
        }
      />
    );
  }
  // Not when loading it *again* fails: the page may hold a half-filled form.
  if (isLoadingError) return <LoadError what="this vault" onRetry={() => void refetch()} />;
  if (vault.access === "none") {
    return (
      <EmptyState
        headingLevel={1}
        icon={Lock}
        title={
          hadAccess ? "Your access to this vault ended" : `You don't have access to ${vault.name}`
        }
        description="Vault access is granted by the workspace's owners and admins. Ask for it here."
        action={
          <div className="flex flex-col items-center gap-4">
            <RequestAccess vaultId={vault.id} vaultName={vault.name} />
            <Link href="/vaults" className={buttonStyles.ghost}>
              Back to vaults
            </Link>
          </div>
        }
      />
    );
  }
  return <>{children(vault)}</>;
}
