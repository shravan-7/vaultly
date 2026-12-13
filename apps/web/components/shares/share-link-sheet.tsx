"use client";

import { useState } from "react";
import { LoadError, Modal, buttonStyles, labelStyles, toast } from "@/components/app";
import { ConfirmDialog } from "@/components/app/confirm-dialog";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/format";
import { useRevokeShareLink, useShareLinkDetail } from "@/lib/shares/hooks";
import { shareService } from "@/services/shares";
import type { ShareLinkDetail, ShareState, ShareView } from "@/types";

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
  const { data, isPending, isError, refetch } = useShareLinkDetail(id);
  return (
    <Modal
      open={!!id}
      onOpenChange={(open) => !open && onClose()}
      title="Share link"
      description={data ? data.secretLabel : undefined}
      width="lg"
    >
      {isPending ? (
        <div className="border-env-line h-24 animate-pulse rounded-sm border" aria-busy="true" />
      ) : isError ? (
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
      <dl className="env-num grid grid-cols-2 gap-x-4 gap-y-4 text-[12.5px] sm:grid-cols-3">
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
          <p className="text-env-cream-mid border-env-line mt-2 rounded-sm border px-4 py-4 text-[13px]">
            Nobody has opened this link yet.
          </p>
        ) : (
          <ul
            aria-label="View history"
            className="border-env-line divide-env-line-soft mt-2 divide-y rounded-sm border"
          >
            {views.map((v) => (
              <li
                key={v.id}
                className="env-num flex flex-wrap items-baseline gap-x-4 gap-y-1 px-4 py-2.5 text-[12.5px]"
              >
                <span className="text-env-cream">{formatDateTime(v.viewedAt)}</span>
                <span className="text-env-cream-mid">{v.ip || "unknown address"}</span>
                <span className="text-env-cream-mid" title={v.userAgent}>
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
      <dd className="text-env-cream-strong mt-1">{value}</dd>
    </div>
  );
}
