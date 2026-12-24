"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { leavingUnasked, setLeaveGuard } from "@/lib/leave-guard";

/**
 * useLeaveGuard - ask before unsaved work is lost
 *
 * While `dirty`, every way off the page waits for an answer: links, the
 * browser's Back button, whatever navigates through confirmLeave(), and
 * (with the browser's own question) a reload or a closed tab. `asking` says
 * a question is open; `leave` and `stay` answer it.
 *
 * Next.js can't block a navigation, so Back is caught with an extra history
 * entry for the same page: Back uses that one up, and the page is still
 * here to ask. Save with router.replace(), which takes the extra entry's place.
 */
export function useLeaveGuard(dirty: boolean) {
  const router = useRouter();
  const [pending, setPending] = useState<{ run: () => void } | null>(null);
  const leaving = useRef(false);
  const extraEntry = useRef(false);

  const ask = (run: () => void) => (dirty ? setPending({ run }) : run());

  useEffect(() => {
    if (!dirty) return;
    leaving.current = false;
    const wait = (run: () => void) =>
      setPending({
        run: () => {
          leaving.current = true;
          run();
        },
      });
    const pushEntry = () => window.history.pushState(null, "", window.location.href);
    if (!extraEntry.current) {
      extraEntry.current = true;
      pushEntry();
    }

    const onClick = (event: MouseEvent) => {
      if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
        return;
      const link = (event.target as Element | null)?.closest?.("a[href]");
      if (!(link instanceof HTMLAnchorElement)) return;
      if ((link.target && link.target !== "_self") || link.hasAttribute("download")) return;
      const url = new URL(link.href);
      if (url.origin !== window.location.origin) return; // beforeunload asks
      if (url.pathname === window.location.pathname && url.search === window.location.search)
        return;
      event.preventDefault();
      event.stopPropagation();
      wait(() => router.replace(`${url.pathname}${url.search}${url.hash}`));
    };
    const onPopState = () => {
      if (leaving.current) return;
      pushEntry();
      wait(() => window.history.go(-2));
    };
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      if (leaving.current || leavingUnasked()) return;
      event.preventDefault();
      event.returnValue = "";
    };

    setLeaveGuard(wait);
    // On window, in the capture phase: before React's own listeners.
    window.addEventListener("click", onClick, true);
    window.addEventListener("popstate", onPopState);
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => {
      setLeaveGuard(null);
      window.removeEventListener("click", onClick, true);
      window.removeEventListener("popstate", onPopState);
      window.removeEventListener("beforeunload", onBeforeUnload);
    };
  }, [dirty, router]);

  return {
    /** Runs `run` once the reader agrees, or at once when nothing is unsaved. */
    ask,
    asking: pending !== null,
    stay: () => setPending(null),
    leave: () => pending?.run(),
  };
}
