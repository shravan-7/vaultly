"use client";

import { useSyncExternalStore } from "react";
import { formatDateTime, timeAgo } from "@/lib/format";

/** One clock for every time on the page, a minute at a time. */
let minute = Date.now();
let timer: ReturnType<typeof setInterval> | undefined;
const watching = new Set<() => void>();

function subscribe(onTick: () => void) {
  watching.add(onTick);
  timer ??= setInterval(() => {
    minute = Date.now();
    for (const tick of watching) tick();
  }, 60_000);
  return () => {
    watching.delete(onTick);
    if (watching.size > 0) return;
    clearInterval(timer);
    timer = undefined;
  };
}

/** When something happened, as people say it: "5 min ago". Pointing at it gives the exact time. */
export function When({ at, className }: { at: string; className?: string }) {
  // The clock may be a minute behind what has just happened: that's "just now".
  const now = useSyncExternalStore(
    subscribe,
    () => minute,
    () => minute,
  );
  return (
    <time dateTime={at} title={formatDateTime(at)} className={className}>
      {timeAgo(at, now)}
    </time>
  );
}
