import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";

/**
 * The selected workspace.
 *
 * Holds only an explicit user choice (persisted to localStorage so the
 * choice survives reloads). The *effective* workspace — what API calls
 * actually target — is the explicit choice, falling back to the first
 * membership; resolving that fallback lives in `resolveWorkspaceId`,
 * which also consults the query cache so no effect has to write state
 * on first load. Clearing the session clears the choice.
 */
interface WorkspaceState {
  workspaceId: string | null;
  setWorkspace: (workspaceId: string) => void;
  clearWorkspace: () => void;
}

export const useWorkspaceStore = create<WorkspaceState>()(
  persist(
    (set) => ({
      workspaceId: null,
      setWorkspace: (workspaceId) => set({ workspaceId }),
      clearWorkspace: () => set({ workspaceId: null }),
    }),
    {
      name: "vaultly-workspace",
      storage: createJSONStorage(() => localStorage),
    },
  ),
);
