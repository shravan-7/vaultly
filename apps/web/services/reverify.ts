import { apiClient } from "./api-client";
import { REVERIFY_PATH } from "@/lib/auth/reverify";

/** Re-verification before sensitive actions (Slice 4.4, API ADR-051). */
export const reverifyService = {
  /** The password, or a code when two-factor is on; lasts 10 minutes. */
  async reverify(proof: { password: string } | { code: string }): Promise<void> {
    await apiClient.post(REVERIFY_PATH, proof);
  },
};
