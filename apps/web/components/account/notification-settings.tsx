"use client";

import { LoadError } from "@/components/app";
import {
  useNotificationPreferences,
  useSetNotificationPreference,
} from "@/lib/notifications/hooks";
import type { NotificationKind } from "@/services/notifications";
import { Loading } from "@/components/app/loading";

const LABELS: Record<NotificationKind, { label: string; hint: string }> = {
  access_requested: {
    label: "Access requests to review",
    hint: "Someone asks for a vault in a workspace you own or administer.",
  },
  access_decided: {
    label: "Decisions on your requests",
    hint: "Your access request is approved or declined.",
  },
  access_expiring: {
    label: "Your access ending",
    hint: "An hour before your access to a vault ends, and when it has.",
  },
  secret_expiring: {
    label: "Secrets about to expire",
    hint: "A week before a secret you look after expires.",
  },
  secret_rotation_due: {
    label: "Secrets due to change",
    hint: "A secret you look after is past the time it should have a new value.",
  },
  secret_received: {
    label: "Secrets you asked for",
    hint: "Someone sends the secret you gave them a link for.",
  },
  workspace_invited: {
    label: "Workspace invitations",
    hint: "Someone invites you. Without the email, accept from the bell.",
  },
  role_changed: {
    label: "Changes to your role",
    hint: "An owner or admin changes your role in a workspace.",
  },
  webhook_disabled: {
    label: "Webhooks turned off",
    hint: "A webhook kept failing in a workspace you own or administer.",
  },
  two_factor_reset: {
    label: "Two-factor resets",
    hint: "Always emailed, so you hear about it if you didn't ask for it.",
  },
};

/**
 * NotificationSettings - which notifications also come by email (Slice 10.1)
 *
 * Everything always shows under the bell; the email is per kind. The
 * two-factor reset email can't be turned off.
 */
export function NotificationSettings() {
  const { data: preferences, isPending, isLoadingError, refetch } = useNotificationPreferences();
  const save = useSetNotificationPreference();

  return (
    <section
      aria-labelledby="notifications-heading"
      className="border-border bg-card rounded-xl border"
    >
      <header className="border-border border-b px-5 py-4">
        <h2 id="notifications-heading" className="text-foreground text-[15px] font-semibold">
          Email notifications
        </h2>
        <p className="text-muted-foreground mt-1 text-[13px]">
          Everything here always shows under the bell. Choose what also comes by email.
        </p>
      </header>
      {isPending && <Loading className="bg-muted m-5 h-40 rounded-sm" />}
      {isLoadingError && (
        <div className="p-5">
          <LoadError what="your preferences" onRetry={() => void refetch()} />
        </div>
      )}
      {preferences && (
        <ul className="divide-border divide-y">
          {preferences.map(({ kind, email, required }) => {
            const text = LABELS[kind];
            if (!text) return null; // a kind from a newer API
            const id = `notify-${kind}`;
            return (
              <li key={kind} className="flex items-center justify-between gap-4 px-5 py-4">
                <div className="min-w-0">
                  <label htmlFor={id} className="text-foreground text-[14px] font-medium">
                    {text.label}
                  </label>
                  <p id={`${id}-hint`} className="text-muted-foreground mt-0.5 text-[13px]">
                    {text.hint}
                  </p>
                </div>
                <input
                  id={id}
                  type="checkbox"
                  className="accent-sage size-4 shrink-0"
                  aria-describedby={`${id}-hint`}
                  checked={email}
                  disabled={required}
                  // Not disabled while saving: that would drop the focus.
                  aria-disabled={save.isPending || undefined}
                  onChange={(e) => {
                    if (!save.isPending) save.mutate({ kind, email: e.target.checked });
                  }}
                />
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
