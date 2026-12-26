import { useMemo } from "react";
import { useRouter as useTanStackRouter, useRouterState } from "@tanstack/react-router";

/**
 * Where the page is, and going elsewhere, by plain address ("/vaults?q=mail").
 * The components use this and <Link>, and nothing else of the router, so only
 * app/router.tsx knows which one it is (ADR-104).
 */

interface NavigateOptions {
  /** false: stay where the page is scrolled to. */
  scroll?: boolean;
}

export function useRouter() {
  const router = useTanStackRouter();
  return useMemo(() => {
    const go = (href: string, replace: boolean, { scroll = true }: NavigateOptions = {}) =>
      void router.navigate({ href, replace, resetScroll: scroll });
    return {
      push: (href: string, options?: NavigateOptions) => go(href, false, options),
      replace: (href: string, options?: NavigateOptions) => go(href, true, options),
    };
  }, [router]);
}

export function usePathname(): string {
  return useRouterState({ select: (state) => state.location.pathname });
}

export function useSearchParams(): URLSearchParams {
  const search = useRouterState({ select: (state) => state.location.searchStr });
  return useMemo(() => new URLSearchParams(search), [search]);
}

/** What the open page's address holds: `{ id }` on /vaults/$id. */
export function useParams<T>(): T {
  const params: unknown = useRouterState({ select: (state) => state.matches.at(-1)?.params });
  return (params ?? {}) as T;
}
