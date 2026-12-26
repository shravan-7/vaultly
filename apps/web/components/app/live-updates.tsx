import { useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ME_QUERY_KEY } from "@/lib/account/hooks";
import { useSession } from "@/lib/auth";
import { gatherTopics } from "@/lib/live/gather";
import { startLiveStream } from "@/lib/live/stream";
import { refreshAll, refreshTopics } from "@/lib/live/topics";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { onWorkspaceRefusal } from "@/lib/workspace/resolve";

/**
 * What the page loaded this short a time before its first stream opened isn't
 * loaded again: that would ask for everything on it twice.
 */
const JUST_LOADED_MS = 2_000;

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
    const changes = gatherTopics((topics) => refreshTopics(queryClient, workspaceId, topics));
    const stop = startLiveStream({
      workspaceId,
      onOpen: (first) => refreshAll(queryClient, workspaceId, first ? JUST_LOADED_MS : 0),
      onChange: changes.add,
      onRefused: (status, code) => {
        // Signed out elsewhere: any request finds that out, and goes to sign-in.
        if (status === 401) void queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
        if (status === 403) onWorkspaceRefusal(code, workspaceId);
      },
    });
    return () => {
      stop();
      changes.stop();
    };
  }, [isAuthenticated, workspaceId, queryClient]);

  return null;
}
