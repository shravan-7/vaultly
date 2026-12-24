"use client";

import { useMemo, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

/**
 * State kept in the URL's query string, so it survives a reload and can be
 * linked, and a way to change it without a history entry. `parse` and
 * `serialize` must be stable (module functions).
 *
 * router.replace updates the URL asynchronously, so what was last asked for
 * is kept until the URL shows it: a second change made before then (two
 * quick clicks) builds on the first instead of on the stale URL.
 */
export function useUrlState<T>(
  parse: (params: URLSearchParams) => T,
  serialize: (state: T) => URLSearchParams,
): [T, (next: T) => void] {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const current = params.toString();
  const fromUrl = useMemo(() => parse(new URLSearchParams(current)), [parse, current]);
  // What was asked for and isn't in the URL yet, and every query string
  // asked for since the URL last caught up (earlier ones land first).
  const [pending, setPending] = useState<{ state: T; asked: string[] } | null>(null);
  const [lastUrl, setLastUrl] = useState(current);
  if (current !== lastUrl) {
    setLastUrl(current);
    // Caught up with the latest ask, or moved somewhere we didn't send it
    // (back, a link): the URL is the truth again. An earlier ask landing
    // keeps the latest one pending.
    const latest = pending?.asked.at(-1);
    if (pending && (current === latest || !pending.asked.includes(current))) setPending(null);
  }
  const set = (next: T) => {
    const qs = serialize(next).toString();
    // Back to what the URL already shows: nothing to wait for (the URL
    // won't change, so a pending ask would never clear).
    if (qs === current) setPending(null);
    else setPending((p) => ({ state: next, asked: [...(p?.asked ?? []), qs] }));
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };
  return [pending?.state ?? fromUrl, set];
}
