"use client";

import { useEffect, useState } from "react";
import { usePathname } from "next/navigation";
import { ACTIVITY } from "@/hooks/use-idle";
import { lastActive, markActive } from "@/lib/auth/activity";
import { signOutIdle } from "@/lib/auth/session";
import { useInstance } from "@/lib/instance";

/** How long before the end it says so; half the time, when that's less. */
const WARN_MS = 60_000;

/**
 * IdleSignOut - ends a session nobody is using (ADR-086)
 *
 * Off unless the operator set IDLE_SIGN_OUT_MINUTES. Activity in any tab
 * counts for all of them, and time passes while the computer sleeps: a
 * session past its time ends at the first look, before anything can be done
 * with it.
 */
export function IdleSignOut() {
  const minutes = useInstance().data?.idleSignOutMinutes ?? 0;
  return minutes > 0 ? <Watch afterMs={minutes * 60_000} /> : null;
}

function Watch({ afterMs }: { afterMs: number }) {
  const [ending, setEnding] = useState(false);
  const pathname = usePathname();

  useEffect(() => {
    let over = false;
    let marked = 0;
    const check = () => {
      if (over) return;
      const at = lastActive();
      if (at === null) return markActive();
      const left = at + afterMs - Date.now();
      setEnding(left <= Math.min(WARN_MS, afterMs / 2));
      if (left > 0) return;
      over = true;
      void signOutIdle();
    };
    const active = () => {
      // Too late: moving the mouse doesn't bring an ended session back.
      const at = lastActive();
      if (over || (at !== null && at + afterMs <= Date.now())) return check();
      if (Date.now() - marked < 1000) return;
      marked = Date.now();
      markActive();
      setEnding(false);
    };
    check();
    const timer = setInterval(check, 1000);
    document.addEventListener("visibilitychange", check);
    for (const name of ACTIVITY) window.addEventListener(name, active, { passive: true });
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", check);
      for (const name of ACTIVITY) window.removeEventListener(name, active);
    };
  }, [afterMs, pathname]);

  return (
    <div role="status" className="fixed inset-x-0 bottom-4 z-[80] flex justify-center px-4">
      {ending && (
        <p className="bg-panel border-border shadow-card text-foreground rounded-xl border px-5 py-3.5 text-[13.5px]">
          Nobody has used Vaultly for a while. You&apos;ll be signed out within a minute; move the
          mouse or press a key to stay.
        </p>
      )}
    </div>
  );
}
