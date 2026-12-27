import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { PartlyDone, byVault, type Placed } from "./by-vault";
import { NO_FILTERS, type SecretListState } from "./filters";
import type { ImportRequest, Secret, SecretBulkInput, VersionFilter } from "@/types";
import { WORKSPACES_QUERY_KEY } from "@/lib/workspace/resolve";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { secretService, type SecretInput, type SecretPatch } from "@/services/secrets";

/**
 * Secret data hooks. Metadata is cached under the workspace-scoped key;
 * decrypted values never are (see useRevealSecret).
 */

/** What a list shows of a secret; the vault's name only across vaults. */
export type ListedSecret = Secret & { vaultName?: string };

/** The secrets of one vault, or (null) of every vault you can open, a page at a time. */
export function useSecrets(vault: string | null, state: SecretListState) {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(
      current?.id,
      ...(vault ? ["vaults", "detail", vault, "secrets"] : ["secrets", "list"]),
      state,
    ),
    queryFn: async ({
      pageParam,
    }): Promise<{ secrets: ListedSecret[]; nextCursor: string | null }> => {
      if (vault) return secretService.listPage(vault, state.filters, pageParam, state.sort);
      const { results, nextCursor } = await secretService.search(
        state.filters,
        pageParam,
        50,
        state.sort,
        state,
      );
      return { secrets: results, nextCursor };
    },
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    enabled: !!current,
    placeholderData: keepPreviousData,
  });
}

/** Secrets that expire within 7 days, or have, across vaults: by date. */
export function useSecretsByExpiry(within: number | "expired") {
  const { current } = useCurrentWorkspace();
  const expired = within === "expired";
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "secrets", "by-expiry", within),
    queryFn: ({ pageParam }) =>
      secretService.search(
        { ...NO_FILTERS, statuses: expired ? ["expired"] : [] },
        pageParam,
        50,
        "expiry",
        expired ? {} : { expiringDays: within },
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    enabled: !!current,
  });
}

/** Secrets across every vault the user can open, for the ⌘K search. */
export function useSecretSearch(q: string) {
  const { current } = useCurrentWorkspace();
  const term = q.trim();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "secrets", "search", term),
    queryFn: () => secretService.search({ ...NO_FILTERS, q: term }),
    enabled: !!current && term.length >= 2,
    placeholderData: keepPreviousData,
    staleTime: 10_000,
  });
}

export function useSecret(vaultId: string, id: string) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "detail", vaultId, "secret", id),
    queryFn: () => secretService.get(vaultId, id),
    enabled: !!current,
    retry: false,
  });
}

/**
 * Decrypts on demand. A mutation, not a query: the values live only in the
 * calling component's state and are gone when it unmounts or re-seals.
 */
export function useRevealSecret(vaultId: string, id: string) {
  return useMutation({ mutationFn: () => secretService.reveal(vaultId, id), gcTime: 0 });
}

/** Which fields are filled in, and what isn't secret in them: whose login, which host (ADR-103). */
export function useSecretOutline(vaultId: string, id: string, enabled: boolean) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "detail", vaultId, "secret", id, "outline"),
    queryFn: () => secretService.outline(vaultId, id),
    enabled: enabled && !!current,
  });
}

/** Decrypts one field; never cached either. */
export function useRevealField(vaultId: string, id: string) {
  return useMutation({
    mutationFn: (field: string) => secretService.revealField(vaultId, id, field),
    gcTime: 0,
  });
}

function useInvalidateSecrets() {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  return async () => {
    await Promise.all([
      // The vault (its secret count) and everything under it.
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "vaults") }),
      queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY }),
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "tags") }),
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "secrets") }),
      queryClient.invalidateQueries({
        queryKey: workspaceScopedKey(current?.id, "secret-health"),
        refetchType: "none",
      }),
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "dashboard") }),
    ]);
  };
}

export function useCreateSecret() {
  const invalidate = useInvalidateSecrets();
  return useMutation({
    mutationFn: ({ vaultId, input }: { vaultId: string; input: SecretInput }) =>
      secretService.create(vaultId, input),
    onSuccess: invalidate,
  });
}

/** A file's import plan; a mutation, since each file and option asks anew. */
export function usePreviewImport(vaultId: string) {
  return useMutation({
    mutationFn: (req: ImportRequest) => secretService.previewImport(vaultId, req),
  });
}

export function useImportSecrets(vaultId: string) {
  const invalidate = useInvalidateSecrets();
  return useMutation({
    mutationFn: (req: ImportRequest) => secretService.runImport(vaultId, req),
    onSuccess: invalidate,
  });
}

export function useUpdateSecret(vaultId: string, id: string) {
  const invalidate = useInvalidateSecrets();
  return useMutation({
    mutationFn: (patch: SecretPatch) => secretService.update(vaultId, id, patch),
    onSuccess: invalidate,
  });
}

export function useExtendSecret(vaultId: string, id: string) {
  const invalidate = useInvalidateSecrets();
  return useMutation({
    mutationFn: (days: 30 | 90 | 365) => secretService.extend(vaultId, id, days),
    onSuccess: invalidate,
  });
}

/** Your favorites and what you opened last (ADR-091): asked for each time, as opening adds to it. */
export function useSecretsAtHand() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "secrets", "at-hand"),
    queryFn: () => secretService.atHand(),
    staleTime: 0,
    enabled: !!current,
  });
}

export function useSetFavorite(id: string) {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  return useMutation({
    mutationFn: (favorite: boolean) => secretService.setFavorite(id, favorite),
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({
          queryKey: workspaceScopedKey(current?.id, "secrets", "at-hand"),
        }),
        queryClient.invalidateQueries({
          queryKey: workspaceScopedKey(current?.id, "secrets", "list"),
        }),
      ]),
  });
}

/**
 * One change to several secrets, of any vaults (ADR-088). A vault's are changed
 * all or none, a vault at a time: `PartlyDone` says which were, when a later
 * one fails.
 */
export function useBulkSecrets() {
  const invalidate = useInvalidateSecrets();
  return useMutation({
    mutationFn: async ({
      secrets,
      ...input
    }: Omit<SecretBulkInput, "secretIds"> & { secrets: Placed[] }) => {
      const changed: string[] = [];
      const done: string[] = [];
      for (const [vaultId, secretIds] of byVault(secrets)) {
        try {
          changed.push(...(await secretService.bulk(vaultId, { ...input, secretIds })));
        } catch (err) {
          throw done.length > 0 ? new PartlyDone(done, err) : err;
        }
        done.push(...secretIds);
      }
      return changed;
    },
    // One vault's may have changed though the next failed.
    onSettled: invalidate,
  });
}

/**
 * Checked when the page opens, unless it was a few minutes ago and no secret has
 * been changed here since: the API decrypts every value for it and records that
 * it was asked. Its key is apart from the other secrets', so a live update
 * doesn't ask again.
 */
export function useSecretHealth(enabled: boolean) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "secret-health"),
    queryFn: () => secretService.health(),
    staleTime: 10 * 60_000,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    enabled: enabled && !!current,
  });
}

/** Where a secret is now, for an address from before it was moved. */
export function useFindSecret(id: string, enabled: boolean) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "secrets", "find", id),
    queryFn: () => secretService.find(id),
    enabled: enabled && !!current,
    retry: false,
  });
}

export function useTrashSecret(vaultId: string, id: string) {
  const invalidate = useInvalidateSecrets();
  return useMutation({
    mutationFn: () => secretService.trash(vaultId, id),
    onSuccess: invalidate,
  });
}

export function useRestoreSecret(vaultId: string, id: string) {
  const invalidate = useInvalidateSecrets();
  return useMutation({
    mutationFn: () => secretService.restore(vaultId, id),
    onSuccess: invalidate,
  });
}

export function useSecretVersions(vaultId: string, id: string, filter?: Partial<VersionFilter>) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(
      current?.id,
      "vaults",
      "detail",
      vaultId,
      "secret",
      id,
      "versions",
      // No filter and an empty one are the same list, asked for once.
      { q: filter?.q ?? "", from: filter?.from ?? "", to: filter?.to ?? "" },
    ),
    queryFn: () => secretService.versions(vaultId, id, filter),
    enabled: !!current,
    placeholderData: keepPreviousData,
  });
}

/**
 * Compares two versions. A mutation, like a reveal: every comparison is
 * audited, and revealed values never go in the query cache.
 */
export function useCompareVersions(vaultId: string, id: string) {
  return useMutation({
    mutationFn: ({ from, to, reveal }: { from: string; to: string; reveal: boolean }) =>
      secretService.compareVersions(vaultId, id, from, to, reveal),
    // Revealed values don't linger in the mutation cache after the dialog.
    gcTime: 0,
  });
}

/** What restoring a version would change (field names only). */
export function useRestorePreview(vaultId: string, id: string, versionId: string | null) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "restore-preview", id, versionId),
    queryFn: () => secretService.restorePreview(vaultId, id, versionId as string),
    enabled: !!current && !!versionId,
    retry: false,
    gcTime: 0,
  });
}

/** Decrypts one old version; like useRevealSecret, never cached. */
export function useRevealVersion(vaultId: string, id: string) {
  return useMutation({
    mutationFn: (versionId: string) => secretService.revealVersion(vaultId, id, versionId),
    gcTime: 0,
  });
}

export function useRestoreVersion(vaultId: string, id: string) {
  const invalidate = useInvalidateSecrets();
  return useMutation({
    mutationFn: (versionId: string) => secretService.restoreVersion(vaultId, id, versionId),
    onSuccess: invalidate,
  });
}

export function useLabelVersion(vaultId: string, id: string) {
  const invalidate = useInvalidateSecrets();
  return useMutation({
    mutationFn: ({ versionId, label }: { versionId: string; label: string }) =>
      secretService.labelVersion(vaultId, id, versionId, label),
    onSuccess: invalidate,
  });
}

/** The workspace's tags in use, for autocomplete. */
export function useWorkspaceTags() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "tags"),
    queryFn: () => secretService.workspaceTags(),
    enabled: !!current,
    staleTime: 60_000,
  });
}
