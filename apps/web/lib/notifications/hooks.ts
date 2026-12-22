"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "@/components/app/toast";
import { getErrorMessage } from "@/lib/api-errors";
import { useSession } from "@/lib/auth";
import {
  notificationService,
  type NotificationKind,
  type NotificationPreference,
} from "@/services/notifications";

export const NOTIFICATIONS_KEY = ["me", "notifications"] as const;
const PREFERENCES_KEY = ["me", "notification-preferences"] as const;

/** The newest `perPage` notifications and the unread count, refreshed once a minute. */
export function useNotifications(perPage: number) {
  const { isAuthenticated } = useSession();
  return useQuery({
    queryKey: [...NOTIFICATIONS_KEY, perPage],
    queryFn: () => notificationService.list(perPage),
    enabled: isAuthenticated,
    refetchInterval: 60_000,
    placeholderData: keepPreviousData,
  });
}

/** Mark one, or all, read. */
export function useNotificationActions() {
  const queryClient = useQueryClient();
  const refresh = () => queryClient.invalidateQueries({ queryKey: NOTIFICATIONS_KEY });
  const onError = (err: unknown) => toast.error("Couldn't mark it read", getErrorMessage(err));
  return {
    markRead: useMutation({
      mutationFn: (id: string) => notificationService.markRead(id),
      onSuccess: refresh,
      onError,
    }),
    markAllRead: useMutation({
      mutationFn: () => notificationService.markAllRead(),
      onSuccess: refresh,
      onError,
    }),
  };
}

/** Which kinds also come by email. */
export function useNotificationPreferences() {
  const { isAuthenticated } = useSession();
  return useQuery({
    queryKey: PREFERENCES_KEY,
    queryFn: () => notificationService.preferences(),
    enabled: isAuthenticated,
  });
}

export function useSetNotificationPreference() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ kind, email }: { kind: NotificationKind; email: boolean }) =>
      notificationService.setPreference(kind, email),
    onSuccess: (preferences) =>
      queryClient.setQueryData<NotificationPreference[]>(PREFERENCES_KEY, preferences),
    onError: (err) => toast.error("Couldn't save that", getErrorMessage(err)),
  });
}
