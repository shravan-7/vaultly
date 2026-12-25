"use client";

import { useDeferredValue, useState } from "react";
import { Inbox, Search } from "lucide-react";
import { PageHeader, buttonStyles, fieldStyles, chipStyle } from "@/components/app";
import { NoPermission } from "@/components/app/no-permission";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { useAskedFor } from "@/hooks/use-asked-for";
import { useUrlState } from "@/hooks/use-url-state";
import { can } from "@/lib/workspace/permissions";
import { useShareLinksEnabled } from "@/lib/shares/hooks";
import type { ShareStatusFilter } from "@/types";
import { AskSecretDialog } from "./ask-secret-dialog";
import { NewLink } from "./new-link";
import { SecretRequestList } from "./secret-request-list";
import { ShareLinkList } from "./share-link-list";

const TABS: { value: ShareStatusFilter; label: string; empty: string }[] = [
  {
    value: "active",
    label: "Active",
    empty: "No active share links.",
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
  const [asking, setAsking] = useAskedFor("ask");
  const [find, setFind] = useState("");
  const search = useDeferredValue(find.trim());
  const enabled = useShareLinksEnabled();
  const tab = TABS.find((t) => t.value === status) ?? TABS[0];
  return (
    <div>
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
                    ? `Links that open a secret in ${workspace.name} for someone without an account.`
                    : `Links you created for secrets in ${workspace.name}.`
                }
                actions={
                  enabled ? (
                    <>
                      {can(workspace.role, "edit_secrets") && (
                        <button
                          type="button"
                          className={buttonStyles.outline}
                          onClick={() => setAsking(true)}
                        >
                          <Inbox size={17} strokeWidth={1.75} aria-hidden="true" />
                          Ask for a secret
                        </button>
                      )}
                      <NewLink />
                    </>
                  ) : undefined
                }
              />
              {enabled && asking && can(workspace.role, "edit_secrets") && (
                <AskSecretDialog onClose={() => setAsking(false)} />
              )}
              {!enabled && (
                <p role="status" className="bg-warning-wash mt-7 rounded-xl px-5 py-4 text-base">
                  Share links are turned off on this instance. No link can be created, and none of
                  these open while it stays off. You can still revoke them.
                </p>
              )}
              <div className="mt-7 flex flex-wrap items-center gap-x-6 gap-y-3">
                <div role="group" aria-label="Link status" className="flex flex-wrap gap-2">
                  {TABS.map((t) => (
                    <button
                      key={t.value}
                      type="button"
                      aria-pressed={status === t.value}
                      className={chipStyle(status === t.value)}
                      onClick={() => setStatus(t.value)}
                    >
                      {t.label}
                    </button>
                  ))}
                </div>
                <div className="relative min-w-56 flex-1 sm:max-w-80">
                  <Search
                    size={17}
                    strokeWidth={1.75}
                    aria-hidden="true"
                    className="text-muted-foreground pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2"
                  />
                  <input
                    type="search"
                    autoComplete="off"
                    aria-label="Find a link"
                    placeholder="Find by secret or by who made it"
                    value={find}
                    onChange={(event) => setFind(event.target.value)}
                    className={`${fieldStyles} pl-10.5`}
                  />
                </div>
              </div>
              <div className="mt-6">
                <ShareLinkList
                  status={status}
                  search={search}
                  showSecret
                  emptyText={search ? "No link matches." : (tab?.empty ?? "")}
                />
              </div>
              <SecretRequestList />
            </>
          )
        }
      </WorkspaceGate>
    </div>
  );
}
