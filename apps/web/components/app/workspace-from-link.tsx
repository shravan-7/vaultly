"use client";

import { useEffect, useRef } from "react";
import { useSearchParams } from "next/navigation";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { useWorkspaceStore } from "@/lib/workspace/store";

/**
 * WorkspaceFromLink - open a link in the workspace it's about
 *
 * Links from outside the app (a chat message, Slice 10.3) end in
 * `?workspace=<id>`: switch to it once, if it's one of theirs. After that
 * the switcher has the say, though the address still names it.
 */
export function WorkspaceFromLink() {
  const wanted = useSearchParams().get("workspace");
  const { workspaces, current, isPending } = useCurrentWorkspace();
  const setWorkspace = useWorkspaceStore((state) => state.setWorkspace);
  const followed = useRef<string | null>(null);
  const currentId = current?.id;
  const theirs = workspaces.some((w) => w.id === wanted);

  useEffect(() => {
    if (!wanted || isPending || followed.current === wanted) return;
    followed.current = wanted;
    if (theirs && currentId !== wanted) setWorkspace(wanted);
  }, [wanted, isPending, theirs, currentId, setWorkspace]);

  return null;
}
