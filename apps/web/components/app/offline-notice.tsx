"use client";

import { useSyncExternalStore } from "react";
import { WifiOff } from "lucide-react";

function subscribe(callback: () => void) {
  window.addEventListener("online", callback);
  window.addEventListener("offline", callback);
  return () => {
    window.removeEventListener("online", callback);
    window.removeEventListener("offline", callback);
  };
}

/** Says so when the browser has no connection: what's on screen may be old. */
export function OfflineNotice() {
  const online = useSyncExternalStore(
    subscribe,
    () => navigator.onLine,
    () => true,
  );
  if (online) return null;
  return (
    <p
      role="alert"
      className="bg-warning-wash text-foreground border-border mb-5 flex items-center justify-center gap-2 rounded-lg border px-4 py-2 text-[13px]"
    >
      <WifiOff size={14} strokeWidth={1.75} aria-hidden="true" className="text-warning" />
      You&apos;re offline. Nothing loads or saves until the connection is back.
    </p>
  );
}
