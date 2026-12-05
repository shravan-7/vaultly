"use client";

import Link from "next/link";
import { Building2 } from "lucide-react";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import type { Workspace } from "@/types";
import { EmptyState } from "./empty-state";
import { LoadError } from "./load-error";
import { buttonStyles } from "./styles";

/**
 * WorkspaceGate - workspace-scoped pages render only inside a workspace
 *
 * Waits for the workspace list, then either hands the current workspace to
 * its children or, for a user with none, shows the "create your first
 * workspace" empty state in place of the page.
 */
export function WorkspaceGate({
  children,
}: {
  children: (workspace: Workspace) => React.ReactNode;
}) {
  const { current, isPending, isError, refetch } = useCurrentWorkspace();

  if (isPending) {
    return <div className="bg-env-cream-faint h-32 animate-pulse rounded-sm" aria-busy="true" />;
  }
  if (isError) return <LoadError what="your workspaces" onRetry={() => void refetch()} />;
  if (!current) {
    return (
      <EmptyState
        icon={Building2}
        title="Create your first workspace"
        description="Vaults and secrets live inside a workspace. Name one to get started."
        action={
          <Link href="/workspaces?new=1" className={`${buttonStyles.primary} env-no-theme`}>
            Create workspace
          </Link>
        }
      />
    );
  }
  return <>{children(current)}</>;
}
