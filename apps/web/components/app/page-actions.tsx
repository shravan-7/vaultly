"use client";

import { useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import { useMediaQuery } from "@/hooks/use-media-query";

/**
 * A page's buttons. On a wide screen they sit in the bar over the page, where
 * they stay in reach while it scrolls; on a small one, under the title.
 */

let slot: HTMLElement | null = null;
const listeners = new Set<() => void>();

/** The bar's place for them: `ref={setActionsSlot}`. */
export function setActionsSlot(element: HTMLElement | null) {
  slot = element;
  listeners.forEach((listener) => listener());
}

const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
};

export function PageActions({ children }: { children: React.ReactNode }) {
  const target = useSyncExternalStore(
    subscribe,
    () => slot,
    () => null,
  );
  const wide = useMediaQuery("(min-width: 1024px)");
  if (wide && target) return createPortal(children, target);
  // Hidden on a wide screen: there it's only until the bar is found.
  return (
    <div
      className={`flex max-w-full shrink-0 flex-wrap items-center gap-3 ${target ? "lg:hidden" : ""}`}
    >
      {children}
    </div>
  );
}
