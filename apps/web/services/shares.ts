import { API_BASE_URL, apiClient } from "./api-client";
import type {
  ApiResponse,
  CreatedShareLink,
  PageMeta,
  PublicShare,
  ShareLink,
  ShareLinkDetail,
  ShareStatusFilter,
  ShareTTL,
  ShareView,
} from "@/types";

export interface ShareInput {
  /** A preset, or `expiresAt` (ISO) for a custom expiry: one of the two. */
  ttl?: ShareTTL | undefined;
  expiresAt?: string | undefined;
  /** An older version to share; the current one when omitted. */
  versionId?: string | undefined;
  maxViews?: number | undefined;
  password?: string | undefined;
  /** Email the creator when the link is opened. */
  notifyOnView?: boolean | undefined;
  /** Who it's for. The person opening the link never sees it. */
  recipient?: string | undefined;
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
    status?: ShareStatusFilter;
    search?: string | undefined;
    page?: number;
  }): Promise<{ links: ShareLink[]; meta: PageMeta }> {
    const response = await apiClient.get<ApiResponse<ShareLink[]> & { meta: PageMeta }>(
      "/share-links",
      { params: { ...params, perPage: 100 } },
    );
    return { links: response.data.data ?? [], meta: response.data.meta };
  },

  async detail(id: string): Promise<ShareLinkDetail> {
    const response = await apiClient.get<ApiResponse<ShareLinkDetail>>(`/share-links/${id}`);
    return response.data.data as ShareLinkDetail;
  },

  /** Views older than the ones the detail holds. */
  async views(id: string, cursor: string): Promise<{ views: ShareView[]; nextCursor: string }> {
    const response = await apiClient.get<ApiResponse<{ views: ShareView[]; nextCursor: string }>>(
      `/share-links/${id}/views`,
      { params: { cursor } },
    );
    return response.data.data as { views: ShareView[]; nextCursor: string };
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

export const SHARE_TOKEN = "X-Share-Token";

export async function publicCall<T>(path: string, init?: RequestInit): Promise<T> {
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

/**
 * The recipient's side of a share link (no account). The token goes in a
 * header, never in a URL a proxy could log (ADR-086).
 */
export const publicShareService = {
  /** Metadata only: never spends a view. */
  inspect(token: string): Promise<PublicShare> {
    return publicCall("/share", { headers: { [SHARE_TOKEN]: token } });
  },

  /** Exchanges the link password for a short-lived unlock token. */
  async unlock(token: string, password: string): Promise<string> {
    const data = await publicCall<{ unlockToken: string }>("/share/unlock", {
      method: "POST",
      headers: { "Content-Type": "application/json", [SHARE_TOKEN]: token },
      body: JSON.stringify({ password }),
    });
    return data.unlockToken;
  },

  /** Spends one view and returns the values. */
  reveal(token: string, unlockToken?: string): Promise<PublicShare> {
    return publicCall("/share?reveal=true", {
      headers: { [SHARE_TOKEN]: token, ...(unlockToken && { "X-Share-Unlock": unlockToken }) },
    });
  },
};
