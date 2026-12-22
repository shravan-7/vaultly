"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { webhookService, type WebhookInput } from "@/services/webhooks";

/** The workspace's webhooks (owners and admins; Slice 10.2). */
export function useWebhooks() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "webhooks"),
    queryFn: () => webhookService.list(),
    enabled: !!current,
  });
}

/** One webhook and its latest deliveries, followed while one is on its way. */
export function useWebhook(id: string) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "webhooks", id),
    queryFn: () => webhookService.get(id),
    enabled: !!current,
    refetchInterval: (query) =>
      query.state.data?.deliveries.some((d) => d.status === "pending") ? 3_000 : 30_000,
  });
}

/** Everything that changes a webhook. */
export function useWebhookActions() {
  const { current } = useCurrentWorkspace();
  const queryClient = useQueryClient();
  const onSuccess = () =>
    queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "webhooks") });
  return {
    create: useMutation({
      mutationFn: (input: WebhookInput) => webhookService.create(input),
      onSuccess,
    }),
    update: useMutation({
      mutationFn: ({ id, ...changes }: Partial<WebhookInput> & { id: string; enabled?: boolean }) =>
        webhookService.update(id, changes),
      onSuccess,
    }),
    remove: useMutation({ mutationFn: (id: string) => webhookService.remove(id), onSuccess }),
    rotateSecret: useMutation({
      mutationFn: (id: string) => webhookService.rotateSecret(id),
      onSuccess,
    }),
    test: useMutation({ mutationFn: (id: string) => webhookService.test(id), onSuccess }),
    redeliver: useMutation({
      mutationFn: ({ id, deliveryId }: { id: string; deliveryId: string }) =>
        webhookService.redeliver(id, deliveryId),
      onSuccess,
    }),
  };
}
