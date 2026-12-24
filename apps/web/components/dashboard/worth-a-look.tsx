"use client";

import { useState, type ReactNode } from "react";
import Link from "next/link";
import { LoadError, Modal } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { useDashboardInsights } from "@/lib/dashboard/hooks";
import { findings } from "@/lib/dashboard/insights";
import { formatDate } from "@/lib/format";
import type { DashboardInsights } from "@/types";
import { Card, CardLink, CardNote, cardList } from "./card";

/**
 * WorthALook - what is unusual or unused, each with the reason it's listed
 *
 * Fixed rules (ADR-095) and not a score, so that whoever reads one can tell
 * whether it matters. None of it is an accusation, and it's worded that way.
 */
export function WorthALook({ className }: { className?: string }) {
  const { data, isLoadingError, refetch } = useDashboardInsights();
  const found = data ? findings(data) : [];
  return (
    <Card title="Worth a look" hint="Unusual or unused" {...(className ? { className } : {})}>
      {isLoadingError ? (
        <LoadError what="what stands out" onRetry={() => void refetch()} />
      ) : !data ? (
        <Loading className="bg-muted h-48 rounded-lg" />
      ) : found.length + data.unusedTotal === 0 ? (
        <CardNote>Nothing stands out right now.</CardNote>
      ) : (
        <ul className={cardList}>
          {found.map((f) => (
            <Item key={f.id} title={f.title} why={f.why}>
              <CardLink href={f.href}>
                {f.link}
                <span className="sr-only">: {f.title}</span>
              </CardLink>
            </Item>
          ))}
          {data.unusedTotal > 0 && <Unused insights={data} />}
        </ul>
      )}
    </Card>
  );
}

function Item({ title, why, children }: { title: string; why: string; children: ReactNode }) {
  return (
    <li className="flex items-center justify-between gap-4 py-3">
      <div className="min-w-0">
        <p className="text-foreground text-[14px] leading-snug font-medium break-words">{title}</p>
        <p className="text-muted-foreground mt-0.5 text-[13px] break-words">{why}</p>
      </div>
      <span className="flex-none">{children}</span>
    </li>
  );
}

function Unused({ insights: { unused, unusedTotal } }: { insights: DashboardInsights }) {
  const [open, setOpen] = useState(false);
  return (
    <Item
      title={
        unusedTotal === 1
          ? "One secret wasn't opened in 90 days"
          : `${unusedTotal.toLocaleString()} secrets weren't opened in 90 days`
      }
      why="Perhaps nobody needs them any more."
    >
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="text-sage text-[13px] font-medium underline underline-offset-4 hover:no-underline"
      >
        See them
      </button>
      <Modal
        open={open}
        onOpenChange={setOpen}
        title="Not opened in 90 days"
        description={
          unusedTotal > unused.length
            ? `The oldest ${unused.length} of ${unusedTotal.toLocaleString()}. Nobody opened or changed them. An app that has its own copy wouldn't show here.`
            : "Nobody opened or changed them. An app that has its own copy wouldn't show here."
        }
      >
        <ul className={cardList}>
          {unused.map((s) => (
            <li key={s.id} className="flex items-baseline justify-between gap-4 py-2.5">
              <span className="min-w-0 text-[14px] break-words">
                <Link
                  href={`/vaults/${s.vaultId}/secrets/${s.id}`}
                  className="text-foreground font-medium underline underline-offset-4 hover:no-underline"
                >
                  {s.label}
                </Link>{" "}
                <span className="text-muted-foreground">{s.vaultName}</span>
              </span>
              <span className="text-faint flex-none text-[13px]">
                Added {formatDate(s.createdAt)}
              </span>
            </li>
          ))}
        </ul>
      </Modal>
    </Item>
  );
}
