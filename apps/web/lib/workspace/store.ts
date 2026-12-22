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
 *
 * `linkedId` is the workspace a link from outside names (Slice 10.3). It
 * comes before the choice until `WorkspaceFromLink` settles it, and isn't
 * persisted.
 */
interface WorkspaceState {
  workspaceId: string | null;
  linkedId: string | null;
  setWorkspace: (workspaceId: string) => void;
  linkWorkspace: (linkedId: string | null) => void;
  clearWorkspace: () => void;
}

export const useWorkspaceStore = create<WorkspaceState>()(
  persist(
    (set) => ({
      workspaceId: null,
      linkedId: null,
      setWorkspace: (workspaceId) => set({ workspaceId, linkedId: null }),
      linkWorkspace: (linkedId) => set({ linkedId }),
      clearWorkspace: () => set({ workspaceId: null, linkedId: null }),
    }),
    {
      name: "vaultly-workspace",
      storage: createJSONStorage(() => localStorage),
      partialize: ({ workspaceId }) => ({ workspaceId }),
    },
  ),
);
