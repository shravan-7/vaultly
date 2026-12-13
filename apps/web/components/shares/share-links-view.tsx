"use client";

import { useState } from "react";
import { PageHeader, buttonStyles } from "@/components/app";
import { NoPermission } from "@/components/app/no-permission";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { can } from "@/lib/workspace/permissions";
import type { ShareStatusFilter } from "@/types";
import { ShareLinkList } from "./share-link-list";

const TABS: { value: ShareStatusFilter; label: string; empty: string }[] = [
  {
    value: "active",
    label: "Active",
    empty: "No active share links. Share a secret from its page to create one.",
  },
  { value: "expired", label: "Expired", empty: "No expired links." },
  { value: "revoked", label: "Revoked", empty: "No revoked links." },
  { value: "exhausted", label: "Used up", empty: "No links have run out of views." },
  { value: "all", label: "All", empty: "No share links yet." },
];

/** ShareLinksView - every share link in the workspace, revocable in place. */
export function ShareLinksView() {
  const [status, setStatus] = useState<ShareStatusFilter>("active");
  const tab = TABS.find((t) => t.value === status) ?? TABS[0];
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
              />
              <div role="tablist" aria-label="Link status" className="mt-6 flex flex-wrap gap-2">
                {TABS.map((t) => (
                  <button
                    key={t.value}
                    type="button"
                    role="tab"
                    aria-selected={status === t.value}
                    className={status === t.value ? buttonStyles.outline : buttonStyles.ghost}
                    onClick={() => setStatus(t.value)}
                  >
                    {t.label}
                  </button>
                ))}
              </div>
              <div className="mt-6" role="tabpanel" aria-label={tab?.label}>
                <ShareLinkList status={status} showSecret emptyText={tab?.empty ?? ""} />
              </div>
            </>
          )
        }
      </WorkspaceGate>
    </div>
  );
}
