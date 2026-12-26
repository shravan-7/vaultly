import { useSyncExternalStore } from "react";
import { resolveSourceUrl } from "@/lib/site";

/**
 * This instance's source (AGPL §13, ADR-056). The web server answers
 * /config.json from its SOURCE_URL, so the published image serves any
 * operator's fork.
 */
let sourceUrl = resolveSourceUrl(undefined);
const listeners = new Set<() => void>();

export async function loadSourceUrl(): Promise<void> {
  try {
    const res = await fetch("/config.json");
    const config = (await res.json()) as { sourceUrl?: string };
    sourceUrl = resolveSourceUrl(config.sourceUrl);
    listeners.forEach((tell) => tell());
  } catch {
    // Development has no such file: this project's own source.
  }
}

function subscribe(tell: () => void): () => void {
  listeners.add(tell);
  return () => listeners.delete(tell);
}

export function useSourceUrl(): string {
  return useSyncExternalStore(subscribe, () => sourceUrl);
}
