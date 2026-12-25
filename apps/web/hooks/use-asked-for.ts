"use client";

import { useEffect, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

/**
 * A dialog an address can open: `/vaults?new=1`. Asked for again while the page
 * is open, it opens again; once it's closed the word leaves the address, so a
 * reload or Back doesn't bring it back.
 */
export function useAskedFor(name: string) {
  const asked = useSearchParams().get(name) === "1";
  const router = useRouter();
  const pathname = usePathname();
  const [open, setOpen] = useState(asked);
  const [wasAsked, setWasAsked] = useState(asked);
  if (asked !== wasAsked) {
    setWasAsked(asked);
    if (asked) setOpen(true);
  }
  useEffect(() => {
    if (!open && asked) router.replace(pathname);
  }, [open, asked, router, pathname]);
  return [open, setOpen] as const;
}
