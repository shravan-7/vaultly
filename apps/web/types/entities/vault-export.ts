/** A vault export (Slice 6.6): asked for, then built by the worker. */
export type VaultExportFormat = "zip" | "env";

export interface VaultExport {
  id: string;
  vaultId: string;
  format: VaultExportFormat;
  status: "pending" | "ready" | "failed";
  fileName: string | null;
  sizeBytes: number | null;
  secretCount: number | null;
  createdAt: string;
  readyAt: string | null;
  /** When the file is deleted (7 days after the request). */
  expiresAt: string;
}

/**
 * A download link for an hour: `url` with S3 storage (presigned), `path`
 * (relative to the API base URL) with local storage.
 */
export interface VaultExportLink {
  url: string | null;
  path: string | null;
  fileName: string;
  expiresAt: string;
}
