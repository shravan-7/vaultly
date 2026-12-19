import type { SecretType } from "./secret";

/** File formats an import reads (Slice 9.1). */
export type ImportFormat = "env" | "bitwarden" | "1password" | "csv";

/** Which CSV column feeds what. */
export interface ImportMapping {
  type: SecretType;
  label: string;
  fields: Record<string, string>;
  description: string;
  tags: string;
  /** Every other column becomes a custom field. */
  rest: boolean;
}

/** A file to import: its text and how to read it. Nothing is kept server-side. */
export interface ImportRequest {
  format: ImportFormat;
  content: string;
  envMode?: "file" | "variables";
  label?: string;
  mapping?: ImportMapping | null;
}

/** What an import would do, or did: names, never values. */
export interface ImportPlan {
  headers: string[] | null;
  planned: {
    row: number;
    label: string;
    type: SecretType;
    fields: string[];
    customFields: string[];
    tags: string[];
  }[];
  problems: { row: number; label: string; reason: string }[];
  /** How many were created; null on a preview. */
  created: number | null;
}

/** The largest file the API reads (4 MiB). */
export const IMPORT_MAX_BYTES = 4 * 1024 * 1024;
