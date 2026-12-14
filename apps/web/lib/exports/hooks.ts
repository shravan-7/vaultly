"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { workspaceScopedKey } from "@/lib/workspace/resolve";
import { exportDownloadUrl, exportService } from "@/services/exports";
import type { VaultExport, VaultExportFormat } from "@/types";

/** While an export is being built, the list checks again this often. */
const PENDING_POLL_MS = 4000;

export function useVaultExports(vaultId: string, enabled = true) {
  const { current } = useCurrentWorkspace();
  const workspaceId = current?.id;
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "vaults", "exports", vaultId),
    queryFn: () => exportService.list(vaultId),
    enabled: !!workspaceId && enabled,
    refetchInterval: (query) =>
      (query.state.data as VaultExport[] | undefined)?.some((e) => e.status === "pending")
        ? PENDING_POLL_MS
        : false,
  });
}

export function useRequestExport(vaultId: string) {
  const { current } = useCurrentWorkspace();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (format: VaultExportFormat) => exportService.create(vaultId, format),
    onSuccess: () =>
      queryClient.invalidateQueries({
        queryKey: workspaceScopedKey(current?.id, "vaults", "exports", vaultId),
      }),
  });
}

/** Gets a fresh link (valid for an hour) and starts the download. */
export async function downloadExport(vaultId: string, exportId: string): Promise<void> {
  const link = await exportService.link(vaultId, exportId);
  window.location.assign(exportDownloadUrl(link));
}
