"use client";

import { useEffect } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { toast } from "@/components/app/toast";
import { useWorkspaces } from "@/lib/workspace/hooks";
import { useWorkspaceStore } from "@/lib/workspace/store";

/**
 * WorkspaceFromLink - open a link in the workspace it's about
 *
 * Links from outside the app (a chat message, Slice 10.3) end in
 * `?workspace=<id>`. It's noted before the workspaces load, so the page's
 * first requests are already about it. Then it's switched to if it's one of
 * theirs, said either way, and taken out of the address: a reload keeps
 * whatever they've switched to since.
 */
export function WorkspaceFromLink() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const wanted = params.get("workspace");
  const rest = new URLSearchParams(params);
  rest.delete("workspace");
  const address = rest.size > 0 ? `${pathname}?${rest}` : pathname;
  const { data: workspaces } = useWorkspaces();

  useEffect(() => {
    if (wanted) useWorkspaceStore.getState().linkWorkspace(wanted);
  }, [wanted]);

  useEffect(() => {
    if (!wanted || !workspaces) return;
    const { workspaceId, setWorkspace, linkWorkspace } = useWorkspaceStore.getState();
    const linked = workspaces.find((w) => w.id === wanted);
    if (linked) {
      setWorkspace(linked.id);
      if (workspaceId && workspaceId !== linked.id) toast.info(`Switched to ${linked.name}`);
    } else {
      linkWorkspace(null);
      toast.error(
        "You're not in that link's workspace",
        "It may have been deleted, or you're signed in to another account.",
      );
    }
    router.replace(address, { scroll: false });
  }, [wanted, workspaces, address, router]);

  return null;
}
