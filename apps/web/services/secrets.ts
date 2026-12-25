import type { SecretFilters, SecretSort } from "@/lib/secrets/filters";
import { FILE_TIMEOUT_MS, apiClient } from "./api-client";
import type {
  ApiResponse,
  EnvironmentTag,
  PageMeta,
  Secret,
  SecretBulkInput,
  SecretHealth,
  SecretsAtHand,
  SecretStatus,
  RestorePreview,
  SecretVersion,
  VersionComparison,
  VersionFilter,
  SecretType,
  CustomField,
  ImportPlan,
  ImportRequest,
  OutlineField,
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
  rotateEveryDays?: number | null;
  fields: Record<string, string>;
  /** On a patch, replaces them all; [] removes them, absent keeps them. */
  customFields?: CustomField[];
}

export type SecretPatch = Partial<Omit<SecretInput, "type">>;

/** One page of a cursor listing. */
export interface SecretsPage {
  secrets: Secret[];
  nextCursor: string | null;
}

/** A secret found across vaults. */
export type SecretSearchResult = Secret & { vaultName: string };

/** The query for filters (the API takes repeated or comma-separated values). */
function filterParams(
  f: SecretFilters,
  cursor: string | undefined,
  limit: number,
  sort: SecretSort = "",
) {
  return {
    q: f.q.trim() || undefined,
    type: f.types.join(",") || undefined,
    environment: f.environments.join(",") || undefined,
    status: f.statuses.join(",") || undefined,
    tags: f.tags.join(",") || undefined,
    tagMatch: f.tags.length > 1 ? f.tagMatch : undefined,
    sort: sort || undefined,
    cursor,
    limit,
  };
}

const base = (vaultId: string) => `/vaults/${vaultId}/secrets`;

/**
 * Secret endpoints (workspace-scoped; the interceptor adds X-Workspace-ID).
 * Only `reveal` returns decrypted values: callers keep those in component
 * state, never in the query cache.
 */
export const secretService = {
  /** What a file would import (Slice 9.1); writes nothing. */
  async previewImport(vaultId: string, req: ImportRequest): Promise<ImportPlan> {
    const response = await apiClient.post<ApiResponse<ImportPlan>>(
      `/vaults/${vaultId}/imports/preview`,
      req,
      { timeout: FILE_TIMEOUT_MS },
    );
    return response.data.data as ImportPlan;
  },

  /** Imports the file: every row that passes, in one go. */
  async runImport(vaultId: string, req: ImportRequest): Promise<ImportPlan> {
    const response = await apiClient.post<ApiResponse<ImportPlan>>(
      `/vaults/${vaultId}/imports`,
      req,
      { timeout: FILE_TIMEOUT_MS },
    );
    return response.data.data as ImportPlan;
  },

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

  /** One page of a vault's secrets by cursor (Slice 5.4). */
  async listPage(
    vaultId: string,
    filters: SecretFilters,
    cursor?: string,
    sort: SecretSort = "",
    limit = 50,
  ): Promise<SecretsPage> {
    const response = await apiClient.get<
      ApiResponse<Secret[]> & { meta: { nextCursor: string; hasMore: boolean } }
    >(base(vaultId), { params: filterParams(filters, cursor, limit, sort) });
    return {
      secrets: response.data.data ?? [],
      nextCursor: response.data.meta?.hasMore ? response.data.meta.nextCursor : null,
    };
  },

  /** Secrets across every vault the caller can open. */
  async search(
    filters: SecretFilters,
    cursor?: string,
    limit = 8,
    sort: SecretSort = "",
    only: { vaultId?: string; favorites?: boolean; expiringDays?: number } = {},
  ): Promise<{ results: SecretSearchResult[]; nextCursor: string | null }> {
    const response = await apiClient.get<
      ApiResponse<SecretSearchResult[]> & { meta: { nextCursor: string; hasMore: boolean } }
    >("/secrets/search", {
      params: {
        ...filterParams(filters, cursor, limit, sort),
        vaultId: only.vaultId || undefined,
        favorites: only.favorites || undefined,
        expiringDays: only.expiringDays,
      },
    });
    return {
      results: response.data.data ?? [],
      nextCursor: response.data.meta?.hasMore ? response.data.meta.nextCursor : null,
    };
  },

  /** Moves the expiry forward by 30, 90 or 365 days. */
  async extend(vaultId: string, id: string, days: 30 | 90 | 365): Promise<Secret> {
    const response = await apiClient.post<ApiResponse<Secret>>(`${base(vaultId)}/${id}/extend`, {
      days,
    });
    return response.data.data as Secret;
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

  /** Decrypts one field: the others never leave the server. */
  async revealField(vaultId: string, id: string, field: string): Promise<string> {
    const response = await apiClient.get<ApiResponse<Secret>>(`${base(vaultId)}/${id}`, {
      params: { field },
    });
    return response.data.data?.fields?.[field] ?? "";
  },

  /** The filled-in fields, with the values that aren't secret (ADR-103). */
  async outline(vaultId: string, id: string): Promise<OutlineField[]> {
    const response = await apiClient.get<ApiResponse<OutlineField[]>>(
      `${base(vaultId)}/${id}/outline`,
    );
    return response.data.data as OutlineField[];
  },

  async create(vaultId: string, input: SecretInput): Promise<Secret> {
    const response = await apiClient.post<ApiResponse<Secret>>(base(vaultId), input);
    return response.data.data as Secret;
  },

  async update(vaultId: string, id: string, patch: SecretPatch): Promise<Secret> {
    const response = await apiClient.patch<ApiResponse<Secret>>(`${base(vaultId)}/${id}`, patch);
    return response.data.data as Secret;
  },

  /** One change to several secrets, all or none; a copy answers with the new ones. */
  async bulk(vaultId: string, input: SecretBulkInput): Promise<string[]> {
    const response = await apiClient.post<ApiResponse<{ secretIds: string[] }>>(
      `${base(vaultId)}/bulk`,
      input,
    );
    return (response.data.data as { secretIds: string[] }).secretIds;
  },

  /** What's wrong with the values in the vaults the caller can open; never a value. */
  async atHand(): Promise<SecretsAtHand> {
    const response = await apiClient.get<ApiResponse<SecretsAtHand>>("/secrets/at-hand");
    return response.data.data as SecretsAtHand;
  },

  async setFavorite(id: string, favorite: boolean): Promise<void> {
    await apiClient.request({
      method: favorite ? "PUT" : "DELETE",
      url: `/secrets/${id}/favorite`,
    });
  },

  async health(): Promise<{ secrets: SecretHealth[]; checked: number; total: number }> {
    const response = await apiClient.get<
      ApiResponse<SecretHealth[]> & { meta: { checked: number; total: number } }
    >("/secrets/health");
    return { secrets: response.data.data ?? [], ...response.data.meta };
  },

  /** A secret in whichever vault it's in now. Metadata only. */
  async find(id: string): Promise<Secret> {
    const response = await apiClient.get<ApiResponse<Secret>>(`/secrets/${id}`);
    return response.data.data as Secret;
  },

  async trash(vaultId: string, id: string): Promise<void> {
    await apiClient.delete(`${base(vaultId)}/${id}`);
  },

  async versions(
    vaultId: string,
    id: string,
    filter?: Partial<VersionFilter>,
  ): Promise<SecretVersion[]> {
    const response = await apiClient.get<ApiResponse<SecretVersion[]>>(
      `${base(vaultId)}/${id}/versions`,
      {
        params: {
          q: filter?.q?.trim() || undefined,
          from: filter?.from || undefined,
          to: filter?.to || undefined,
        },
      },
    );
    return response.data.data ?? [];
  },

  /** Two versions field by field; values only with `reveal` (no-store, audited). */
  async compareVersions(
    vaultId: string,
    id: string,
    from: string,
    to: string,
    reveal: boolean,
  ): Promise<VersionComparison> {
    const response = await apiClient.get<ApiResponse<VersionComparison>>(
      `${base(vaultId)}/${id}/versions/compare`,
      { params: { from, to, reveal: reveal || undefined } },
    );
    return response.data.data as VersionComparison;
  },

  /** The fields a restore would change, by name. */
  async restorePreview(vaultId: string, id: string, versionId: string): Promise<RestorePreview> {
    const response = await apiClient.get<ApiResponse<RestorePreview>>(
      `${base(vaultId)}/${id}/versions/${versionId}/restore-preview`,
    );
    return response.data.data as RestorePreview;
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
