"use client";

import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import type { DashboardSummary } from "@/types";

/** The workspaces whose first steps someone put away, in this browser. */
export const useHiddenFirstSteps = create<{ ids: string[]; hide: (id: string) => void }>()(
  persist(
    (set) => ({
      ids: [],
      hide: (id) => set((s) => ({ ids: [...s.ids.filter((x) => x !== id), id] })),
    }),
    { name: "vaultly.first-steps-hidden", storage: createJSONStorage(() => localStorage) },
  ),
);

export interface FirstStep {
  title: string;
  hint: string;
  href: string;
  done: boolean;
}

/** What a new workspace needs, or null once it has it all. `people` counts open invitations too. */
export function firstSteps(
  counts: Pick<DashboardSummary, "vaults" | "secrets">,
  people: number,
): FirstStep[] | null {
  const steps = [
    {
      title: "Make a vault",
      hint: "Secrets live in vaults, and access is given per vault.",
      href: "/vaults?new=1",
      done: counts.vaults > 0,
    },
    {
      title: "Store a secret",
      hint: "Type one in, or import them from another password manager.",
      href: "/vaults",
      done: counts.secrets > 0,
    },
    {
      title: "Invite someone",
      hint: "Choose the vaults they can open as you invite them.",
      href: "/settings/members",
      done: people > 1,
    },
  ];
  return steps.every((s) => s.done) ? null : steps;
}
