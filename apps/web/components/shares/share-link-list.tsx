"use client";

import { useState } from "react";
import Link from "next/link";
import { LockKeyhole } from "lucide-react";
import { When } from "@/components/app/when";
import { ConfirmDialog, LoadError, Mark, buttonStyles, toast } from "@/components/app";
import { ShowMore } from "@/components/app/show-more";
import { count, formatDateTime, relativeDays } from "@/lib/format";
import { useRevokeShareLink, useShareLinks } from "@/lib/shares/hooks";
import type { ShareLink, ShareStatusFilter } from "@/types";
import { SHARE_STATE } from "./share-state";
import { ShareLinkSheet } from "./share-link-sheet";
import { Loading } from "@/components/app/loading";

/** "3 of 5 views", or "3 views" when the link has no limit. */
export function viewsLabel(l: Pick<ShareLink, "viewCount" | "maxViews">): string {
  return l.maxViews !== null
    ? `${l.viewCount} of ${count(l.maxViews, "view")}`
    : count(l.viewCount, "view");
}

/**
 * ShareLinkList - links and their use: views spent, expiry, password, and
 * revoke. Scoped to one secret, or (showSecret) the whole workspace.
 */
export function ShareLinkList({
  secretId,
  status = "active",
  search = "",
  showSecret = false,
  emptyText,
}: {
  secretId?: string;
  status?: ShareStatusFilter;
  /** By the secret's name, who made the link, or who it's for. */
  search?: string;
  showSecret?: boolean;
  emptyText: string;
}) {
  const query = useShareLinks({
    ...(secretId ? { secretId } : {}),
    status,
    ...(search ? { search } : {}),
  });
  const revoke = useRevokeShareLink();
  const [revoking, setRevoking] = useState<ShareLink | null>(null);
  const [openId, setOpenId] = useState<string | null>(null);
  const { data, isPending, isLoadingError, refetch } = query;
  // A link made between pages can repeat one across them: show each once.
  const links = [
    ...new Map((data?.pages ?? []).flatMap((p) => p.links).map((l) => [l.id, l])).values(),
  ];

  if (isPending) {
    return <Loading className="border-border bg-card h-20 rounded-xl border" />;
  }
  if (isLoadingError) return <LoadError what="share links" onRetry={() => void refetch()} />;
  if (links.length === 0) {
    return (
      <p className="text-muted-foreground border-border border-t py-4 text-base">{emptyText}</p>
    );
  }

  return (
    <>
      <ul className="divide-border border-border divide-y border-t" aria-label="Share links">
        {links.map((l) => (
          <li key={l.id} className="flex flex-wrap items-center gap-x-5 gap-y-2 py-3.5">
            <div className="min-w-0 flex-1 basis-56">
              {showSecret && (
                <Link
                  href={`/vaults/${l.vaultId}/secrets/${l.secretId}`}
                  className="text-foreground block truncate text-base font-semibold"
                >
                  {l.secretLabel}
                </Link>
              )}
              {l.recipient && (
                <p className="text-foreground text-base break-words">For {l.recipient}</p>
              )}
              <p className="text-muted-foreground mt-0.5 text-sm">
                Version {l.versionNumber}
                {l.creatorEmail && ` · by ${l.creatorName || l.creatorEmail}`} · made{" "}
                <When at={l.createdAt} />
              </p>
              <p className="text-muted-foreground mt-0.5 text-sm">
                {viewsLabel(l)}
                {l.lastViewedAt && (
                  <>
                    , the last <When at={l.lastViewedAt} />
                  </>
                )}{" "}
                ·{" "}
                {l.state === "active"
                  ? `expires ${relativeDays(l.expiresAt)}`
                  : `expiry ${formatDateTime(l.expiresAt)}`}
                {l.passwordProtected && (
                  <span className="ml-2 inline-flex items-center gap-1">
                    <LockKeyhole size={11} strokeWidth={1.75} aria-hidden="true" />
                    password
                  </span>
                )}
              </p>
            </div>
            <Mark tone={SHARE_STATE[l.state].tone}>{SHARE_STATE[l.state].label}</Mark>
            <button
              type="button"
              className={buttonStyles.ghost}
              onClick={() => setOpenId(l.id)}
              aria-label={`Details for link ${l.recipient ? `for ${l.recipient}, ` : ""}created ${formatDateTime(l.createdAt)}`}
            >
              Details
            </button>
            {l.state === "active" && (
              <button
                type="button"
                className={buttonStyles.ghost}
                onClick={() => setRevoking(l)}
                aria-label={`Revoke link ${l.recipient ? `for ${l.recipient}, ` : ""}created ${formatDateTime(l.createdAt)}`}
              >
                Revoke
              </button>
            )}
          </li>
        ))}
      </ul>
      <ShowMore query={query} />
      <ShareLinkSheet id={openId} onClose={() => setOpenId(null)} />
      <ConfirmDialog
        open={!!revoking}
        onOpenChange={(open) => !open && setRevoking(null)}
        title="Revoke this link?"
        description="It stops working immediately for anyone who has it. This can't be undone."
        confirmLabel="Revoke link"
        onConfirm={async () => {
          if (!revoking) return;
          await revoke.mutateAsync(revoking.id);
          toast.success("Link revoked");
        }}
      />
    </>
  );
}
