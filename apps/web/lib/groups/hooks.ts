"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { groupService } from "@/services/groups";

/**
 * Group hooks (ADR-090). Keys live under ["ws", id, "vaults", …]: what a
 * group holds decides who can open which vault, so the two refresh together.
 */

export function useGroups(enabled = true) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "groups"),
    queryFn: () => groupService.list(),
    enabled: enabled && !!current,
  });
}

export function useGroup(id: string) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "groups", id),
    queryFn: () => groupService.get(id),
    enabled: !!current,
  });
}

interface Item {
  id: string;
  kind: "members" | "vaults";
  itemId: string;
}

export function useGroupActions() {
  const { current } = useCurrentWorkspace();
  const queryClient = useQueryClient();
  const onSuccess = () =>
    Promise.all(
      ["vaults", "service-accounts", "members"].map((key) =>
        queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, key) }),
      ),
    );
  return {
    create: useMutation({ mutationFn: (name: string) => groupService.create(name), onSuccess }),
    rename: useMutation({
      mutationFn: ({ id, name }: { id: string; name: string }) => groupService.rename(id, name),
      onSuccess,
    }),
    remove: useMutation({ mutationFn: (id: string) => groupService.remove(id), onSuccess }),
    add: useMutation({
      mutationFn: ({ id, kind, itemId }: Item) => groupService.add(id, kind, itemId),
      onSuccess,
    }),
    take: useMutation({
      mutationFn: ({ id, kind, itemId }: Item) => groupService.take(id, kind, itemId),
      onSuccess,
    }),
  };
}
