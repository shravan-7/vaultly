import type { EnvironmentTag, SecretStatus, SecretType } from "@/types";
import { ENVIRONMENT_TAGS } from "@/types";
import { SECRET_TYPES } from "./types";

/** `expiring` is not a stored status: active secrets expiring within 7 days. */
export type StatusFilter = SecretStatus | "expiring";

export const STATUS_FILTERS: { value: StatusFilter; label: string }[] = [
  { value: "active", label: "Active" },
  { value: "expiring", label: "Expiring soon" },
  { value: "expired", label: "Expired" },
  { value: "trashed", label: "Trash" },
];

/**
 * What a secret list is narrowed to. Several values of one filter are ORed,
 * filters are ANDed; tags match all or any of them (Slice 5.4).
 */
export interface SecretFilters {
  q: string;
  types: SecretType[];
  environments: EnvironmentTag[];
  statuses: StatusFilter[];
  tags: string[];
  tagMatch: "all" | "any";
}

export const NO_FILTERS: SecretFilters = {
  q: "",
  types: [],
  environments: [],
  statuses: [],
  tags: [],
  tagMatch: "all",
};

const TYPE_VALUES = new Set<string>(SECRET_TYPES.map((s) => s.type));
const ENV_VALUES = new Set<string>(ENVIRONMENT_TAGS.map((e) => e.value));
const STATUS_VALUES = new Set<string>(STATUS_FILTERS.map((s) => s.value));

/** Values of a repeated and/or comma-separated query parameter, kept if allowed. */
function list<T extends string>(params: URLSearchParams, name: string, allowed?: Set<string>): T[] {
  const values = params
    .getAll(name)
    .flatMap((v) => v.split(","))
    .map((v) => v.trim())
    .filter((v) => v !== "" && (!allowed || allowed.has(v)));
  return [...new Set(values)] as T[];
}

/** Reads filters from a URL's query string; anything unknown is dropped. */
export function parseFilters(params: URLSearchParams): SecretFilters {
  return {
    q: params.get("q") ?? "",
    types: list<SecretType>(params, "type", TYPE_VALUES),
    environments: list<EnvironmentTag>(params, "environment", ENV_VALUES),
    statuses: list<StatusFilter>(params, "status", STATUS_VALUES),
    tags: list<string>(params, "tags"),
    tagMatch: params.get("tagMatch") === "any" ? "any" : "all",
  };
}

/** The query string for filters; empty filters leave no trace in the URL. */
export function serializeFilters(f: SecretFilters): URLSearchParams {
  const params = new URLSearchParams();
  if (f.q.trim() !== "") params.set("q", f.q.trim());
  for (const t of f.types) params.append("type", t);
  for (const e of f.environments) params.append("environment", e);
  for (const s of f.statuses) params.append("status", s);
  if (f.tags.length > 0) params.set("tags", f.tags.join(","));
  if (f.tags.length > 1 && f.tagMatch === "any") params.set("tagMatch", "any");
  return params;
}

export function hasFilters(f: SecretFilters): boolean {
  return (
    f.q.trim() !== "" ||
    f.types.length > 0 ||
    f.environments.length > 0 ||
    f.statuses.length > 0 ||
    f.tags.length > 0
  );
}

/** Adds `value` to `values` if absent, else removes it. */
export function toggle<T>(values: T[], value: T): T[] {
  return values.includes(value) ? values.filter((v) => v !== value) : [...values, value];
}

/** The order of a secret list; "" is the best match, else the last updated. */
export type SecretSort = "" | "updated" | "name" | "expiry";

/** What the secret list keeps in its URL. */
export interface SecretListState {
  filters: SecretFilters;
  sort: SecretSort;
  /** Across vaults only: one vault's id, or "" for all of them. */
  vaultId: string;
  /** Across vaults only: what the viewer marked as a favorite. */
  favorites: boolean;
}

const VAULT_ID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;

const SORTS: readonly string[] = ["updated", "name", "expiry"] satisfies SecretSort[];

export function parseListState(params: URLSearchParams): SecretListState {
  const sort = params.get("sort") ?? "";
  const vaultId = params.get("vault") ?? "";
  return {
    filters: parseFilters(params),
    sort: SORTS.includes(sort) ? (sort as SecretSort) : "",
    vaultId: VAULT_ID.test(vaultId) ? vaultId : "",
    favorites: params.get("favorites") === "1",
  };
}

export function serializeListState({
  filters,
  sort,
  vaultId,
  favorites,
}: SecretListState): URLSearchParams {
  const params = serializeFilters(filters);
  if (vaultId) params.set("vault", vaultId);
  if (favorites) params.set("favorites", "1");
  if (sort) params.set("sort", sort);
  return params;
}
