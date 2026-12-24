"use client";

import Link from "next/link";
import { Link2 } from "lucide-react";
import { PageHeader, buttonStyles, tabBar, tabStyle } from "@/components/app";
import { NoPermission } from "@/components/app/no-permission";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { useUrlState } from "@/hooks/use-url-state";
import { can } from "@/lib/workspace/permissions";
import { useShareLinksEnabled } from "@/lib/shares/hooks";
import type { ShareStatusFilter } from "@/types";
import { SecretRequestList } from "./secret-request-list";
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
  { value: "locked", label: "Locked", empty: "No links are locked." },
  { value: "all", label: "All", empty: "No share links yet." },
];

const parseStatus = (params: URLSearchParams): ShareStatusFilter =>
  TABS.find((t) => t.value === params.get("status"))?.value ?? "active";
const serializeStatus = (status: ShareStatusFilter) =>
  new URLSearchParams(status === "active" ? {} : { status });

/** ShareLinksView - every share link in the workspace, revocable in place. */
export function ShareLinksView() {
  const [status, setStatus] = useUrlState(parseStatus, serializeStatus);
  const enabled = useShareLinksEnabled();
  const tab = TABS.find((t) => t.value === status) ?? TABS[0];
  return (
    <div className="mx-auto max-w-6xl">
      <WorkspaceGate>
        {(workspace) =>
          !can(workspace.role, "share_secrets") ? (
            <NoPermission page what="Share links" who="members, admins and the owner" />
          ) : (
            <>
              <PageHeader
                title="Share links"
                description={
                  can(workspace.role, "manage_share_links")
                    ? `Links that open a secret in ${workspace.name} for someone without an account. Create them from a secret's page in the vaults.`
                    : `Links you created for secrets in ${workspace.name}. Create them from a secret's page in the vaults.`
                }
                actions={
                  <Link href="/vaults" className={buttonStyles.outline}>
                    <Link2 size={14} strokeWidth={1.75} aria-hidden="true" />
                    Open vaults
                  </Link>
                }
              />
              {!enabled && (
                <p
                  role="status"
                  className="border-border bg-card mt-6 rounded-xl border px-4 py-3 text-[13px]"
                >
                  Share links are turned off on this instance. No link can be created, and none of
                  these open while it stays off. You can still revoke them.
                </p>
              )}
              <div role="group" aria-label="Link status" className={`${tabBar} mt-6`}>
                {TABS.map((t) => (
                  <button
                    key={t.value}
                    type="button"
                    aria-pressed={status === t.value}
                    className={tabStyle(status === t.value)}
                    onClick={() => setStatus(t.value)}
                  >
                    {t.label}
                  </button>
                ))}
              </div>
              <div className="mt-6">
                <ShareLinkList status={status} showSecret emptyText={tab?.empty ?? ""} />
              </div>
              <SecretRequestList />
            </>
          )
        }
      </WorkspaceGate>
    </div>
  );
}
