"use client";

import { useEffect, useState } from "react";
import { formatDateTime } from "@/lib/format";

/** The last hour of a grant counts down instead of naming the time (Slice 3.3). */
const COUNTDOWN_MS = 60 * 60 * 1000;

/**
 * When a grant ends, after a label like "access": "expires in 45 min" in its
 * last hour, "ended" once past, else "until Dec 5, 2026, 02:15 PM".
 */
export function accessEnds(expiresAt: string, now: number): string {
  const left = new Date(expiresAt).getTime() - now;
  if (left <= 0) return "ended";
  if (left <= COUNTDOWN_MS) return `expires in ${Math.max(1, Math.ceil(left / 60_000))} min`;
  return `until ${formatDateTime(expiresAt)}`;
}

/**
 * The same as a phrase of its own: "Expires in 45 min", "Access ended", or
 * "Access until Dec 5, 2026, 02:15 PM".
 */
export function accessEndsLabel(expiresAt: string, now: number): string {
  const ends = accessEnds(expiresAt, now);
  return ends.startsWith("expires") ? `E${ends.slice(1)}` : `Access ${ends}`;
}

/** The current time, re-read every `everyMs` so countdowns stay current. */
export function useNow(everyMs = 30_000): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), everyMs);
    return () => clearInterval(id);
  }, [everyMs]);
  return now;
}

/**
 * Calls `onEnd` just after `expiresAt` passes (if it's within a day), so a
 * page left open learns its access ended without waiting for a click.
 */
export function useAtExpiry(expiresAt: string | undefined | null, onEnd: () => void) {
  useEffect(() => {
    if (!expiresAt) return;
    const wait = new Date(expiresAt).getTime() - Date.now() + 1000;
    if (wait > 24 * 60 * 60 * 1000) return;
    const id = setTimeout(onEnd, Math.max(0, wait));
    return () => clearTimeout(id);
  }, [expiresAt, onEnd]);
}
