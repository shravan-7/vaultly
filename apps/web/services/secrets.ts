import { apiClient } from "./api-client";
import type {
  ApiResponse,
  EnvironmentTag,
  ExpiringSecret,
  PageMeta,
  Secret,
  SecretStatus,
  SecretVersion,
  SecretType,
} from "@/types";

export interface SecretListParams {
  type?: SecretType | undefined;
  environmentTag?: EnvironmentTag | undefined;
  /** `expiring`: active secrets expiring within 7 days. */
  status?: SecretStatus | "expiring" | undefined;
  tags?: string[] | undefined;
  search?: string | undefined;
  page?: number;
  perPage?: number;
}

export interface SecretInput {
  type: SecretType;
  label: string;
  description: string;
  tags: string[];
  environmentTag: EnvironmentTag;
  expiresAt?: string | null;
  fields: Record<string, string>;
}

export type SecretPatch = Partial<Omit<SecretInput, "type">>;

const base = (vaultId: string) => `/vaults/${vaultId}/secrets`;

/**
 * Secret endpoints (workspace-scoped; the interceptor adds X-Workspace-ID).
 * Only `reveal` returns decrypted values: callers keep those in component
 * state, never in the query cache.
 */
export const secretService = {
  async list(
    vaultId: string,
    { tags, ...params }: SecretListParams = {},
  ): Promise<{ secrets: Secret[]; meta: PageMeta }> {
    const response = await apiClient.get<ApiResponse<Secret[]> & { meta: PageMeta }>(
      base(vaultId),
      {
        params: {
          ...params,
          search: params.search || undefined,
          tags: tags && tags.length > 0 ? tags.join(",") : undefined,
        },
      },
    );
    return { secrets: response.data.data ?? [], meta: response.data.meta };
  },

  /** Moves the expiry forward by 30, 90 or 365 days. */
  async extend(vaultId: string, id: string, days: 30 | 90 | 365): Promise<Secret> {
    const response = await apiClient.post<ApiResponse<Secret>>(`${base(vaultId)}/${id}/extend`, {
      days,
    });
    return response.data.data as Secret;
  },

  /** The next secrets to expire across the vaults the caller can open. */
  async expiring(limit: number): Promise<ExpiringSecret[]> {
    const response = await apiClient.get<ApiResponse<ExpiringSecret[]>>("/secrets/expiring", {
      params: { limit },
    });
    return response.data.data ?? [];
  },

  async get(vaultId: string, id: string): Promise<Secret> {
    const response = await apiClient.get<ApiResponse<Secret>>(`${base(vaultId)}/${id}`);
    return response.data.data as Secret;
  },

  /** Decrypts. The response is never cached by the browser (no-store). */
  async reveal(vaultId: string, id: string): Promise<Secret> {
    const response = await apiClient.get<ApiResponse<Secret>>(`${base(vaultId)}/${id}`, {
      params: { reveal: true },
    });
    return response.data.data as Secret;
  },

  async create(vaultId: string, input: SecretInput): Promise<Secret> {
    const response = await apiClient.post<ApiResponse<Secret>>(base(vaultId), input);
    return response.data.data as Secret;
  },

  async update(vaultId: string, id: string, patch: SecretPatch): Promise<Secret> {
    const response = await apiClient.patch<ApiResponse<Secret>>(`${base(vaultId)}/${id}`, patch);
    return response.data.data as Secret;
  },

  async trash(vaultId: string, id: string): Promise<void> {
    await apiClient.delete(`${base(vaultId)}/${id}`);
  },

  async versions(vaultId: string, id: string): Promise<SecretVersion[]> {
    const response = await apiClient.get<ApiResponse<SecretVersion[]>>(
      `${base(vaultId)}/${id}/versions`,
    );
    return response.data.data ?? [];
  },

  /** Decrypts one version (no-store). */
  async revealVersion(vaultId: string, id: string, versionId: string): Promise<SecretVersion> {
    const response = await apiClient.get<ApiResponse<SecretVersion>>(
      `${base(vaultId)}/${id}/versions/${versionId}`,
      { params: { reveal: true } },
    );
    return response.data.data as SecretVersion;
  },

  async restoreVersion(
    vaultId: string,
    id: string,
    versionId: string,
  ): Promise<{ newVersionNumber: number }> {
    const response = await apiClient.post<ApiResponse<{ newVersionNumber: number }>>(
      `${base(vaultId)}/${id}/versions/${versionId}/restore`,
    );
    return response.data.data as { newVersionNumber: number };
  },

  async labelVersion(
    vaultId: string,
    id: string,
    versionId: string,
    versionLabel: string,
  ): Promise<SecretVersion> {
    const response = await apiClient.patch<ApiResponse<SecretVersion>>(
      `${base(vaultId)}/${id}/versions/${versionId}/label`,
      { versionLabel },
    );
    return response.data.data as SecretVersion;
  },

  /** Tags in use across the current workspace, most used first. */
  async workspaceTags(): Promise<{ tag: string; secretCount: number }[]> {
    const response =
      await apiClient.get<ApiResponse<{ tag: string; secretCount: number }[]>>("/tags");
    return response.data.data ?? [];
  },

  async restore(vaultId: string, id: string): Promise<Secret> {
    const response = await apiClient.post<ApiResponse<Secret>>(`${base(vaultId)}/${id}/restore`);
    return response.data.data as Secret;
  },
};
