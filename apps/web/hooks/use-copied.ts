"use client";

import { useEffect, useRef, useState } from "react";

/**
 * useCopied - the "copied" acknowledgment, raced safely
 *
 * Two rules a naive `setTimeout(() => setCopied(false))` breaks:
 * - clicking copy twice leaves the first timer pending, so the checkmark
 *   can vanish early;
 * - unmounting mid-window fires a set on a gone component.
 * The timer is held in a ref, cleared before each re-arm, and cleared
 * on unmount.
 */
export function useCopied(resetMs: number) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );

  const markCopied = () => {
    if (timer.current) clearTimeout(timer.current);
    setCopied(true);
    timer.current = setTimeout(() => setCopied(false), resetMs);
  };

  return { copied, markCopied };
}
