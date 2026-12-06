"use client";

import { useState } from "react";
import { PageHeader, fieldStyles } from "@/components/app";
import { NoPermission } from "@/components/app/no-permission";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { cn } from "@/lib/utils";
import { can } from "@/lib/workspace/permissions";
import { ShareLinkList } from "./share-link-list";

/** ShareLinksView - every share link in the workspace, revocable in place. */
export function ShareLinksView() {
  const [status, setStatus] = useState<"active" | "all">("active");
  return (
    <div className="mx-auto max-w-5xl">
      <WorkspaceGate>
        {(workspace) =>
          !can(workspace.role, "share_secrets") ? (
            <NoPermission what="Share links" who="members, admins and the owner" />
          ) : (
            <>
              <PageHeader
                title="Share links"
                description={
                  can(workspace.role, "manage_share_links")
                    ? `Links that open a secret in ${workspace.name} for someone without an account. Create them from a secret's page.`
                    : `Links you created for secrets in ${workspace.name}. Create them from a secret's page.`
                }
                actions={
                  <select
                    aria-label="Which links"
                    value={status}
                    onChange={(e) => setStatus(e.target.value as "active" | "all")}
                    className={cn(fieldStyles, "w-auto")}
                  >
                    <option value="active">Active</option>
                    <option value="all">All, including ended</option>
                  </select>
                }
              />
              <div className="mt-8">
                <ShareLinkList
                  status={status}
                  showSecret
                  emptyText={
                    status === "active"
                      ? "No active share links. Share a secret from its page to create one."
                      : "No share links yet."
                  }
                />
              </div>
            </>
          )
        }
      </WorkspaceGate>
    </div>
  );
}
