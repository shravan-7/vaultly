"use client";

import { useState } from "react";
import Link from "next/link";
import { LockKeyhole } from "lucide-react";
import { ConfirmDialog, LoadError, buttonStyles, toast } from "@/components/app";
import { ShowMore } from "@/components/app/show-more";
import { formatDateTime, relativeDays } from "@/lib/format";
import { useRevokeShareLink, useShareLinks } from "@/lib/shares/hooks";
import type { ShareLink, ShareState, ShareStatusFilter } from "@/types";
import { ShareLinkSheet } from "./share-link-sheet";
import { Loading } from "@/components/app/loading";

const STATE_STYLE: Record<ShareState, string> = {
  active: "text-sage",
  expired: "text-faint",
  exhausted: "text-faint",
  revoked: "text-error",
  locked: "text-error",
};

/** "3 / 5 views", or "3 views" when the link has no limit. */
export function viewsLabel(l: Pick<ShareLink, "viewCount" | "maxViews">): string {
  const unit = l.viewCount === 1 && l.maxViews === null ? "view" : "views";
  return l.maxViews !== null ? `${l.viewCount} / ${l.maxViews} ${unit}` : `${l.viewCount} ${unit}`;
}

/**
 * ShareLinkList - links and their use: views spent, expiry, password, and
 * revoke. Scoped to one secret, or (showSecret) the whole workspace.
 */
export function ShareLinkList({
  secretId,
  status = "active",
  showSecret = false,
  emptyText,
}: {
  secretId?: string;
  status?: ShareStatusFilter;
  showSecret?: boolean;
  emptyText: string;
}) {
  const query = useShareLinks({
    ...(secretId ? { secretId } : {}),
    status,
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
      <p className="text-muted-foreground border-border bg-card rounded-xl border px-5 py-5 text-[13.5px]">
        {emptyText}
      </p>
    );
  }

  return (
    <>
      <ul
        className="border-border bg-card divide-border-subtle divide-y rounded-xl border"
        aria-label="Share links"
      >
        {links.map((l) => (
          <li key={l.id} className="flex flex-wrap items-center gap-x-5 gap-y-2 px-4 py-3 sm:px-5">
            <span
              className={`w-16 shrink-0 font-mono text-[13px] lowercase tabular-nums ${STATE_STYLE[l.state]}`}
            >
              {l.state}
            </span>
            <div className="min-w-0 flex-1 basis-56">
              {showSecret && (
                <Link
                  href={`/vaults/${l.vaultId}/secrets/${l.secretId}`}
                  className="text-foreground block truncate text-[14px] font-medium"
                >
                  {l.secretLabel}
                </Link>
              )}
              <p className="text-muted-foreground font-mono text-[13px] tabular-nums">
                v{l.versionNumber} · {viewsLabel(l)} ·{" "}
                {l.lastViewedAt ? `last viewed ${formatDateTime(l.lastViewedAt)}` : "never viewed"}{" "}
                ·{" "}
                {l.state === "active"
                  ? `expires ${relativeDays(l.expiresAt)}`
                  : formatDateTime(l.expiresAt)}
                {l.passwordProtected && (
                  <span className="ml-2 inline-flex items-center gap-1">
                    <LockKeyhole size={11} strokeWidth={1.75} aria-hidden="true" />
                    password
                  </span>
                )}
              </p>
              <p className="text-faint font-mono text-[13px] tabular-nums">
                created {formatDateTime(l.createdAt)}
              </p>
            </div>
            <button
              type="button"
              className={buttonStyles.ghost}
              onClick={() => setOpenId(l.id)}
              aria-label={`Details for link created ${formatDateTime(l.createdAt)}`}
            >
              Details
            </button>
            {l.state === "active" && (
              <button
                type="button"
                className={buttonStyles.ghost}
                onClick={() => setRevoking(l)}
                aria-label={`Revoke link created ${formatDateTime(l.createdAt)}`}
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
