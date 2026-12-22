"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import {
  webhookService,
  type WebhookChanges,
  type WebhookDelivery,
  type WebhookInput,
} from "@/services/webhooks";

/** The workspace's webhooks (owners and admins; Slice 10.2). */
export function useWebhooks() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "webhooks"),
    queryFn: () => webhookService.list(),
    enabled: !!current,
  });
}

/** Being sent now, not waiting hours for its next try. */
const isOnItsWay = (d: WebhookDelivery) =>
  d.status === "pending" &&
  (!d.nextAttemptAt || new Date(d.nextAttemptAt).getTime() < Date.now() + 5_000 || !d.error);

/** One webhook and its latest deliveries, followed while one is on its way. */
export function useWebhook(id: string) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "webhooks", id),
    queryFn: () => webhookService.get(id),
    enabled: !!current,
    refetchInterval: (query) => (query.state.data?.deliveries.some(isOnItsWay) ? 3_000 : 30_000),
  });
}

/** The cache drops these with the dialog: they hold a URL or a signing secret. */
const forgotten = { gcTime: 0 };

/** Everything that changes a webhook. */
export function useWebhookActions() {
  const { current } = useCurrentWorkspace();
  const queryClient = useQueryClient();
  const onSuccess = () =>
    queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "webhooks") });
  return {
    create: useMutation({
      mutationFn: (input: WebhookInput) => webhookService.create(input),
      ...forgotten,
      onSuccess,
    }),
    update: useMutation({
      mutationFn: ({ id, ...changes }: WebhookChanges & { id: string }) =>
        webhookService.update(id, changes),
      ...forgotten,
      onSuccess,
    }),
    remove: useMutation({ mutationFn: (id: string) => webhookService.remove(id), onSuccess }),
    rotateSecret: useMutation({
      mutationFn: (id: string) => webhookService.rotateSecret(id),
      ...forgotten,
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
