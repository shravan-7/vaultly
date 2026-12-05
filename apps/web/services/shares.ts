import { API_BASE_URL, apiClient } from "./api-client";
import type {
  ApiResponse,
  CreatedShareLink,
  PageMeta,
  PublicShare,
  ShareLink,
  ShareTTL,
} from "@/types";

export interface ShareInput {
  ttl: ShareTTL;
  maxViews?: number | undefined;
  password?: string | undefined;
}

/** Share link management (authenticated, workspace-scoped). */
export const shareService = {
  async create(vaultId: string, secretId: string, input: ShareInput): Promise<CreatedShareLink> {
    const response = await apiClient.post<ApiResponse<CreatedShareLink>>(
      `/vaults/${vaultId}/secrets/${secretId}/share`,
      { ...input, password: input.password || undefined },
    );
    return response.data.data as CreatedShareLink;
  },

  async list(params: {
    secretId?: string | undefined;
    status?: "active" | "all";
  }): Promise<{ links: ShareLink[]; meta: PageMeta }> {
    const response = await apiClient.get<ApiResponse<ShareLink[]> & { meta: PageMeta }>(
      "/share-links",
      { params: { ...params, perPage: 100 } },
    );
    return { links: response.data.data ?? [], meta: response.data.meta };
  },

  async revoke(id: string): Promise<void> {
    await apiClient.delete(`/share-links/${id}`);
  },
};

/** An error from the public share endpoints, with the API's error code. */
export class ShareError extends Error {
  constructor(
    readonly code: string,
    message: string,
    readonly status: number,
  ) {
    super(message);
  }
}

async function publicCall<T>(path: string, init?: RequestInit): Promise<T> {
  // Plain fetch, not apiClient: a recipient has no session, and the auth
  // interceptors must never try to refresh one on a 401 (wrong password).
  const res = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    credentials: "omit",
    cache: "no-store",
    referrerPolicy: "no-referrer",
  });
  const body = (await res.json().catch(() => null)) as ApiResponse<T> | null;
  if (!res.ok || !body?.data) {
    throw new ShareError(
      body?.error?.code ?? "network_error",
      body?.error?.message ?? "Couldn't reach Vaultly. Try again.",
      res.status,
    );
  }
  return body.data;
}

/** The recipient's side of a share link (no account). */
export const publicShareService = {
  /** Metadata only: never spends a view. */
  inspect(token: string): Promise<PublicShare> {
    return publicCall(`/share/${encodeURIComponent(token)}`);
  },

  /** Exchanges the link password for a short-lived unlock token. */
  async unlock(token: string, password: string): Promise<string> {
    const data = await publicCall<{ unlockToken: string }>(
      `/share/${encodeURIComponent(token)}/unlock`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ password }),
      },
    );
    return data.unlockToken;
  },

  /** Spends one view and returns the values. */
  reveal(token: string, unlockToken?: string): Promise<PublicShare> {
    return publicCall(`/share/${encodeURIComponent(token)}?reveal=true`, {
      headers: unlockToken ? { "X-Share-Unlock": unlockToken } : {},
    });
  },
};
