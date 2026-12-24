"use client";

import { useState } from "react";
import { LoadError, Modal, buttonStyles, labelStyles, toast } from "@/components/app";
import { ConfirmDialog } from "@/components/app/confirm-dialog";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/format";
import { useRevokeShareLink, useShareLinkDetail } from "@/lib/shares/hooks";
import { shareService } from "@/services/shares";
import type { ShareLinkDetail, ShareState, ShareView } from "@/types";
import { Loading } from "@/components/app/loading";

const STATE_LABEL: Record<ShareState, string> = {
  active: "Active",
  expired: "Expired",
  revoked: "Revoked",
  exhausted: "Used up",
  locked: "Locked",
};

function viewsText(l: Pick<ShareLinkDetail, "viewCount" | "maxViews">): string {
  return l.maxViews !== null ? `${l.viewCount} / ${l.maxViews}` : `${l.viewCount}, no limit`;
}

/**
 * ShareLinkSheet - one link: its settings, who opened it, and Revoke
 *
 * The history lists each opening's time, address and browser, newest first
 * (the newest 50, then older ones on request). Address and browser are the
 * creator's alone: the public page never shows anything about viewers.
 */
export function ShareLinkSheet({ id, onClose }: { id: string | null; onClose: () => void }) {
  const { data, isPending, isLoadingError, refetch } = useShareLinkDetail(id);
  return (
    <Modal
      open={!!id}
      onOpenChange={(open) => !open && onClose()}
      title="Share link"
      description={data ? data.secretLabel : undefined}
      width="lg"
    >
      {isPending ? (
        <Loading className="border-border bg-card h-24 rounded-xl border" />
      ) : isLoadingError ? (
        <LoadError what="this share link" onRetry={() => void refetch()} />
      ) : (
        // Keyed by link, so older pages loaded for one never show under another.
        <SheetBody key={data.id} link={data} onRevoked={onClose} />
      )}
    </Modal>
  );
}

function SheetBody({ link, onRevoked }: { link: ShareLinkDetail; onRevoked: () => void }) {
  const revoke = useRevokeShareLink();
  const [confirming, setConfirming] = useState(false);
  const [older, setOlder] = useState<ShareView[]>([]);
  const [cursor, setCursor] = useState(link.nextCursor);
  const [loadingOlder, setLoadingOlder] = useState(false);
  // A refetch can move rows from the newest page into the ones loaded
  // earlier, so merge by id.
  const views = [...new Map([...link.views, ...older].map((v) => [v.id, v])).values()];

  const loadOlder = async () => {
    setLoadingOlder(true);
    try {
      const page = await shareService.views(link.id, cursor);
      setOlder((prev) => [...prev, ...page.views]);
      setCursor(page.nextCursor);
    } catch (err) {
      toast.error("Couldn't load older views", getErrorMessage(err));
    } finally {
      setLoadingOlder(false);
    }
  };

  return (
    <div className="mt-5 space-y-6">
      <dl className="grid grid-cols-2 gap-x-4 gap-y-4 font-mono text-[13px] tabular-nums sm:grid-cols-3">
        <Item label="Status" value={STATE_LABEL[link.state]} />
        <Item label="Views" value={viewsText(link)} />
        <Item label="Version" value={`v${link.versionNumber}`} />
        <Item label="Expires" value={formatDateTime(link.expiresAt)} />
        <Item label="Password" value={link.passwordProtected ? "required" : "none"} />
        <Item label="Email on open" value={link.notifyOnView ? "on" : "off"} />
      </dl>

      <section aria-labelledby="share-views-heading">
        <h3 id="share-views-heading" className={labelStyles}>
          Opened
        </h3>
        {views.length === 0 ? (
          <p className="text-muted-foreground border-border mt-2 rounded-sm border px-4 py-4 text-[13px]">
            Nobody has opened this link yet.
          </p>
        ) : (
          <ul
            aria-label="View history"
            className="border-border bg-card divide-border-subtle mt-2 divide-y rounded-xl border"
          >
            {views.map((v) => (
              <li
                key={v.id}
                className="flex flex-wrap items-baseline gap-x-4 gap-y-1 px-4 py-2.5 font-mono text-[13px] tabular-nums"
              >
                <span className="text-foreground">{formatDateTime(v.viewedAt)}</span>
                <span className="text-muted-foreground">{v.ip || "unknown address"}</span>
                <span className="text-muted-foreground" title={v.userAgent}>
                  {v.browser}
                </span>
              </li>
            ))}
          </ul>
        )}
        {cursor !== "" && (
          <button
            type="button"
            className={`${buttonStyles.outline} mt-3`}
            onClick={() => void loadOlder()}
            disabled={loadingOlder}
          >
            {loadingOlder ? "Loading…" : "Show older views"}
          </button>
        )}
      </section>

      {link.state === "active" && (
        <div className="flex justify-end">
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => setConfirming(true)}
          >
            Revoke link
          </button>
        </div>
      )}
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Revoke this link?"
        description="It stops working immediately for anyone who has it. This can't be undone."
        confirmLabel="Revoke link"
        onConfirm={async () => {
          await revoke.mutateAsync(link.id);
          toast.success("Link revoked");
          onRevoked();
        }}
      />
    </div>
  );
}

function Item({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className={labelStyles}>{label}</dt>
      <dd className="text-foreground mt-1">{value}</dd>
    </div>
  );
}
