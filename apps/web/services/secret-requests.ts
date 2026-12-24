import { apiClient } from "./api-client";
import { publicCall, SHARE_TOKEN } from "./shares";
import type {
  ApiResponse,
  PageMeta,
  PublicSecretRequest,
  SecretRequest,
  SecretType,
  ShareTTL,
} from "@/types";

export interface SecretRequestInput {
  type: SecretType;
  label: string;
  message: string;
  ttl: ShareTTL;
}

/** Asking for secrets (authenticated, workspace-scoped). */
export const secretRequestService = {
  /** The link's path, given once. */
  async create(vaultId: string, input: SecretRequestInput): Promise<string> {
    const response = await apiClient.post<ApiResponse<{ path: string }>>(
      `/vaults/${vaultId}/secret-requests`,
      input,
    );
    return (response.data.data as { path: string }).path;
  },

  async list(page: number): Promise<{ requests: SecretRequest[]; meta: PageMeta }> {
    const response = await apiClient.get<ApiResponse<SecretRequest[]> & { meta: PageMeta }>(
      "/secret-requests",
      { params: { page, perPage: 100 } },
    );
    return { requests: response.data.data ?? [], meta: response.data.meta };
  },

  async withdraw(id: string): Promise<void> {
    await apiClient.delete(`/secret-requests/${id}`);
  },
};

/** The other side: whoever has the link, without an account. */
export const publicSecretRequestService = {
  inspect(token: string): Promise<PublicSecretRequest> {
    return publicCall("/secret-request", { headers: { [SHARE_TOKEN]: token } });
  },

  async answer(token: string, fields: Record<string, string>): Promise<void> {
    await publicCall("/secret-request", {
      method: "POST",
      headers: { "Content-Type": "application/json", [SHARE_TOKEN]: token },
      body: JSON.stringify({ fields }),
    });
  },
};
