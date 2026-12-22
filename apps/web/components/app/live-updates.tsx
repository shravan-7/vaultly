"use client";

import { useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ME_QUERY_KEY } from "@/lib/account/hooks";
import { useSession } from "@/lib/auth";
import { startLiveStream } from "@/lib/live/stream";
import { refreshAll, refreshTopics } from "@/lib/live/topics";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { onWorkspaceRefusal } from "@/lib/workspace/resolve";

/** A burst of changes is loaded once: this long after the last load at the earliest. */
const MIN_GAP_MS = 3_000;

/**
 * LiveUpdates - show changes as they happen (Slice 10.5)
 *
 * Listens for the current workspace's changes and the user's notifications,
 * and loads again what's on screen. Without the stream the pages still poll,
 * so they're the same a little later.
 */
export function LiveUpdates() {
  const queryClient = useQueryClient();
  const { isAuthenticated } = useSession();
  const { current } = useCurrentWorkspace();
  const workspaceId = current?.id;

  useEffect(() => {
    if (!isAuthenticated || !workspaceId) return;
    const changed = new Set<string>();
    let timer: ReturnType<typeof setTimeout> | undefined;
    let loadedAt = 0;
    const load = () => {
      timer = undefined;
      loadedAt = Date.now();
      refreshTopics(queryClient, workspaceId, [...changed]);
      changed.clear();
    };
    const stop = startLiveStream({
      workspaceId,
      onOpen: (again) => {
        if (again) refreshAll(queryClient, workspaceId);
      },
      onChange: (topics) => {
        for (const topic of topics) changed.add(topic);
        // A little at random, or every open page would ask at once.
        timer ??= setTimeout(
          load,
          Math.max(loadedAt + MIN_GAP_MS - Date.now(), 0) + Math.random() * 300,
        );
      },
      onRefused: (status, code) => {
        // Signed out elsewhere: any request finds that out, and goes to sign-in.
        if (status === 401) void queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
        if (status === 403) onWorkspaceRefusal(code, workspaceId);
      },
    });
    return () => {
      stop();
      clearTimeout(timer);
    };
  }, [isAuthenticated, workspaceId, queryClient]);

  return null;
}
