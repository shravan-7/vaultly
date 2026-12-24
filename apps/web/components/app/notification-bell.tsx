"use client";

import { useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Popover } from "@base-ui/react/popover";
import { Bell, Check } from "lucide-react";
import { formatDateTime } from "@/lib/format";
import { confirmLeave } from "@/lib/leave-guard";
import { describeNotification } from "@/lib/notifications/describe";
import { useNotificationActions, useNotifications } from "@/lib/notifications/hooks";
import { storePendingInviteId } from "@/lib/workspace/pending-invite";
import { useWorkspaceStore } from "@/lib/workspace/store";
import type { AppNotification } from "@/services/notifications";
import { LoadError } from "./load-error";
import { Loading } from "@/components/app/loading";

/** The first look, and the most the API returns at once. */
const FIRST = 15;
const MOST = 100;

/**
 * NotificationBell - what needs you, from every workspace (Slice 10.1)
 *
 * The count is what's unread. Opening one marks it read and goes to what
 * it's about, switching workspace if it's in another; each can also be
 * marked read in place, or all at once. Which kinds also come by email is
 * in Settings → Notifications.
 */
export function NotificationBell() {
  const [open, setOpen] = useState(false);
  const [perPage, setPerPage] = useState(FIRST);
  const { data, isError, isFetching, refetch } = useNotifications(perPage);
  const { markRead, markAllRead } = useNotificationActions();
  const setWorkspace = useWorkspaceStore((state) => state.setWorkspace);
  const router = useRouter();
  const popup = useRef<HTMLDivElement>(null);

  const unread = data?.unread ?? 0;
  const notifications = data?.notifications ?? [];
  const more = data ? data.total > notifications.length && perPage < MOST : false;

  const follow = (n: AppNotification) => {
    setOpen(false);
    confirmLeave(() => go(n));
  };
  const go = (n: AppNotification) => {
    if (!n.readAt) markRead.mutate(n.id);
    if (n.kind === "workspace_invited") {
      // Not a member yet, so there's no workspace to switch to.
      if (n.data.inviteId) storePendingInviteId(n.data.inviteId);
    } else if (n.workspace) {
      setWorkspace(n.workspace.id);
    }
    router.push(describeNotification(n).href);
  };

  return (
    <Popover.Root
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) {
          setPerPage(FIRST);
          void refetch();
        }
      }}
    >
      <Popover.Trigger
        aria-label={unread > 0 ? `Notifications, ${unread} unread` : "Notifications"}
        className="text-muted-foreground hover:bg-muted hover:text-foreground relative flex size-11 items-center justify-center rounded-lg transition-colors lg:size-8"
      >
        <Bell size={16} strokeWidth={1.75} aria-hidden="true" />
        {unread > 0 && (
          <span
            aria-hidden="true"
            className="bg-sage-wash border-sage-line text-sage absolute top-1 right-1 flex h-4 min-w-4 items-center justify-center rounded-full border px-1 text-[12px] leading-none font-semibold tabular-nums lg:-top-1 lg:-right-1"
          >
            {unread > 99 ? "99+" : unread}
          </span>
        )}
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner align="end" side="bottom" sideOffset={8} className="z-50">
          <Popover.Popup
            ref={popup}
            className="bg-panel border-border shadow-card flex max-h-[min(560px,80dvh)] w-[min(380px,calc(100vw-1rem))] flex-col rounded-lg border"
          >
            <div className="border-border flex items-center justify-between gap-3 border-b px-4 py-3">
              <Popover.Title className="text-foreground text-[14px] font-semibold">
                Notifications
              </Popover.Title>
              {unread > 0 && (
                <button
                  type="button"
                  className="text-muted-foreground hover:text-foreground text-[13px] font-medium transition-colors"
                  disabled={markAllRead.isPending}
                  onClick={() => {
                    // The button goes once nothing is unread: keep the focus inside.
                    popup.current?.focus();
                    markAllRead.mutate();
                  }}
                >
                  Mark all read
                </button>
              )}
            </div>

            <div className="min-h-0 flex-1 overflow-y-auto">
              {isError && !data ? (
                <div className="p-4">
                  <LoadError what="your notifications" onRetry={() => void refetch()} />
                </div>
              ) : !data ? (
                <Loading className="bg-muted m-4 h-16 rounded-sm" />
              ) : notifications.length === 0 ? (
                <p className="text-muted-foreground px-4 py-10 text-center text-[13px]">
                  Nothing yet. Access requests, invitations and expiry warnings show up here.
                </p>
              ) : (
                <ul className="divide-border divide-y" aria-label="Notifications">
                  {notifications.map((n) => (
                    <NotificationRow
                      key={n.id}
                      notification={n}
                      onFollow={() => follow(n)}
                      onRead={() => markRead.mutate(n.id)}
                    />
                  ))}
                </ul>
              )}
              {more && (
                <button
                  type="button"
                  className="text-muted-foreground hover:bg-muted hover:text-foreground border-border w-full border-t py-3 text-[13px] font-medium transition-colors"
                  disabled={isFetching}
                  onClick={() => setPerPage((n) => Math.min(n * 3, MOST))}
                >
                  Show older
                </button>
              )}
            </div>

            <div className="border-border border-t px-4 py-2.5">
              <Link
                href="/settings/notifications"
                onClick={() => setOpen(false)}
                className="text-muted-foreground hover:text-foreground text-[13px] font-medium transition-colors"
              >
                Choose what also comes by email
              </Link>
            </div>
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  );
}

function NotificationRow({
  notification: n,
  onFollow,
  onRead,
}: {
  notification: AppNotification;
  onFollow: () => void;
  onRead: () => void;
}) {
  const { title, detail } = describeNotification(n);
  const unread = !n.readAt;
  return (
    <li className="hover:bg-muted flex items-start gap-1 pr-2 transition-colors">
      <button
        type="button"
        onClick={onFollow}
        className="flex min-w-0 flex-1 items-start gap-3 py-3 pl-4 text-left"
      >
        <span
          aria-hidden="true"
          className={`mt-1.5 size-1.5 shrink-0 rounded-full ${unread ? "bg-sage" : "bg-transparent"}`}
        />
        <span className="min-w-0 flex-1">
          <span
            className={`block text-[13px] leading-snug break-words ${
              unread ? "text-foreground font-medium" : "text-muted-foreground"
            }`}
          >
            {unread && <span className="sr-only">Unread: </span>}
            {title}
          </span>
          {detail && (
            <span className="text-muted-foreground mt-0.5 block text-[13px] break-words">
              {detail}
            </span>
          )}
          <span className="text-faint mt-1 block truncate text-[13px] tabular-nums">
            {n.workspace ? `${n.workspace.name} · ` : ""}
            {formatDateTime(n.createdAt)}
          </span>
        </span>
      </button>
      {unread && (
        <button
          type="button"
          onClick={(e) => {
            // This button goes once it's read: move on to the row's own.
            e.currentTarget.closest("li")?.querySelector("button")?.focus();
            onRead();
          }}
          aria-label={`Mark read: ${title}`}
          title="Mark read"
          className="text-faint hover:text-foreground mt-2 flex size-8 shrink-0 items-center justify-center rounded-sm transition-colors"
        >
          <Check size={14} strokeWidth={1.75} aria-hidden="true" />
        </button>
      )}
    </li>
  );
}
