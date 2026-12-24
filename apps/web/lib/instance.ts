"use client";

import { useQuery } from "@tanstack/react-query";
import { instanceService } from "@/services/instance";

/** What anyone may know about this instance. */
export function useInstance() {
  return useQuery({ queryKey: ["instance"], queryFn: instanceService.get, staleTime: 60_000 });
}

/** How many days deleted things can be restored; the default until it's known. */
export function useTrashDays(): number {
  return useInstance().data?.trashRetentionDays ?? 30;
}
