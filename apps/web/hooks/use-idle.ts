"use client";

import { useEffect, useState } from "react";

/** What counts as using the page. */
export const ACTIVITY = ["keydown", "pointerdown", "pointermove", "wheel", "touchstart"] as const;

/** Whether the page has gone `afterMs` without a key, a click or a movement. */
export function useIdle(afterMs: number): boolean {
  const [idle, setIdle] = useState(false);
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;
    const active = () => {
      clearTimeout(timer);
      timer = setTimeout(() => setIdle(true), afterMs);
      setIdle(false);
    };
    active();
    for (const name of ACTIVITY) window.addEventListener(name, active, { passive: true });
    return () => {
      clearTimeout(timer);
      for (const name of ACTIVITY) window.removeEventListener(name, active);
    };
  }, [afterMs]);
  return idle;
}
