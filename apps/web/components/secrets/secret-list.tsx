"use client";

import { useDeferredValue, useState } from "react";
import Link from "next/link";
import { KeyRound, Plus, Search, X } from "lucide-react";
import { EmptyState, LoadError, buttonStyles, fieldStyles } from "@/components/app";
import { formatDate, relativeDays } from "@/lib/format";
import { cn } from "@/lib/utils";
import { useSecrets } from "@/lib/secrets/hooks";
import { useCan } from "@/lib/workspace/permissions";
import { SECRET_TYPES, secretTypeSpec } from "@/lib/secrets/types";
import {
  ENVIRONMENT_TAGS,
  type EnvironmentTag,
  type SecretStatus,
  type SecretType,
  type Vault,
} from "@/types";
import { EnvBadge, StatusBadge, TagChip } from "./badges";

/**
 * SecretList - a vault's secrets, metadata only
 *
 * Search plus type, environment, status and tag filters, with every active
 * filter shown as a removable chip. Values never appear here;
 * each row opens the secret, where they can be revealed.
 */
const STATUS_LABEL: Record<SecretStatus | "expiring", string> = {
  active: "Active",
  expiring: "Expiring soon",
  expired: "Expired",
  trashed: "Trash",
};

export function SecretList({ vault }: { vault: Vault }) {
  const [search, setSearch] = useState("");
  const [type, setType] = useState<SecretType | "">("");
  const [env, setEnv] = useState<EnvironmentTag | "">("");
  const [tags, setTags] = useState<string[]>([]);
  const [status, setStatus] = useState<SecretStatus | "expiring" | "">("");
  const canCreate = useCan()("edit_secrets");
  const deferredSearch = useDeferredValue(search.trim());

  const { data, isPending, isError, refetch } = useSecrets(vault.id, {
    search: deferredSearch || undefined,
    type: type || undefined,
    environmentTag: env || undefined,
    tags,
    status: status || undefined,
  });
  const secrets = data?.secrets ?? [];
  const filtered =
    deferredSearch !== "" || type !== "" || env !== "" || tags.length > 0 || status !== "";
  const newHref = `/vaults/${vault.id}/secrets/new`;

  const clearFilters = () => {
    setSearch("");
    setType("");
    setEnv("");
    setTags([]);
    setStatus("");
  };

  // Every active filter as a removable chip (the "active filters" bar).
  const activeFilters: { key: string; label: string; clear: () => void }[] = [
    ...(deferredSearch
      ? [{ key: "search", label: `“${deferredSearch}”`, clear: () => setSearch("") }]
      : []),
    ...(type ? [{ key: "type", label: secretTypeSpec(type).label, clear: () => setType("") }] : []),
    ...(env
      ? [
          {
            key: "env",
            label: ENVIRONMENT_TAGS.find((e) => e.value === env)?.label ?? env,
            clear: () => setEnv(""),
          },
        ]
      : []),
    ...(status ? [{ key: "status", label: STATUS_LABEL[status], clear: () => setStatus("") }] : []),
    ...tags.map((tag) => ({
      key: `tag:${tag}`,
      label: `#${tag}`,
      clear: () => setTags(tags.filter((t) => t !== tag)),
    })),
  ];

  if (!isPending && !isError && secrets.length === 0 && !filtered) {
    return (
      <EmptyState
        icon={KeyRound}
        title="No secrets yet"
        description="Secrets you store in this vault are encrypted at rest and only decrypted when you reveal them."
        action={
          canCreate && (
            <Link href={newHref} className={`${buttonStyles.primary} env-no-theme`}>
              <Plus size={15} strokeWidth={2} aria-hidden="true" />
              New secret
            </Link>
          )
        }
      />
    );
  }

  return (
    <section aria-label="Secrets" className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <div className="relative min-w-56 flex-1">
          <Search
            size={14}
            strokeWidth={1.75}
            aria-hidden="true"
            className="text-env-cream-dim pointer-events-none absolute top-1/2 left-3 -translate-y-1/2"
          />
          <input
            type="search"
            aria-label="Search secrets"
            placeholder="Search label, description, tags"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            className={`${fieldStyles} pl-9`}
          />
        </div>
        <select
          aria-label="Filter by type"
          value={type}
          onChange={(event) => setType(event.target.value as SecretType | "")}
          className={cn(fieldStyles, "w-auto sm:w-44")}
        >
          <option value="">All types</option>
          {SECRET_TYPES.map((spec) => (
            <option key={spec.type} value={spec.type}>
              {spec.label}
            </option>
          ))}
        </select>
        <select
          aria-label="Filter by environment"
          value={env}
          onChange={(event) => setEnv(event.target.value as EnvironmentTag | "")}
          className={cn(fieldStyles, "w-auto sm:w-44")}
        >
          <option value="">All environments</option>
          {ENVIRONMENT_TAGS.map((e) => (
            <option key={e.value} value={e.value}>
              {e.label}
            </option>
          ))}
        </select>
        <select
          aria-label="Filter by status"
          value={status}
          onChange={(event) => setStatus(event.target.value as SecretStatus | "expiring" | "")}
          className={cn(fieldStyles, "w-auto sm:w-40")}
        >
          <option value="">Not trashed</option>
          <option value="active">Active</option>
          <option value="expiring">Expiring soon</option>
          <option value="expired">Expired</option>
          <option value="trashed">Trash</option>
        </select>
        {canCreate && (
          <Link href={newHref} className={`${buttonStyles.primary} env-no-theme`}>
            <Plus size={15} strokeWidth={2} aria-hidden="true" />
            New secret
          </Link>
        )}
      </div>

      {activeFilters.length > 0 && (
        <div className="flex flex-wrap items-center gap-2" aria-label="Active filters">
          <span className="env-label text-[10px]">Filters</span>
          {activeFilters.map((f) => (
            <button
              key={f.key}
              type="button"
              onClick={f.clear}
              className="env-num border-env-cream-dim text-env-cream inline-flex h-6 items-center gap-1 rounded-sm border px-2 text-[11.5px]"
              aria-label={`Remove filter ${f.label}`}
            >
              {f.label}
              <X size={11} strokeWidth={2} aria-hidden="true" />
            </button>
          ))}
          <button
            type="button"
            className={`${buttonStyles.ghost} h-6 px-2 text-[12px]`}
            onClick={clearFilters}
          >
            Clear all
          </button>
        </div>
      )}

      {isPending ? (
        <div className="border-env-line h-40 animate-pulse rounded-sm border" aria-busy="true" />
      ) : isError ? (
        <LoadError what="secrets" onRetry={() => void refetch()} />
      ) : secrets.length === 0 ? (
        <div className="border-env-line flex flex-wrap items-center justify-between gap-3 rounded-sm border px-5 py-6">
          <p className="text-env-cream-mid text-[14px]">No secrets match these filters.</p>
          <button type="button" className={buttonStyles.ghost} onClick={clearFilters}>
            Clear filters
          </button>
        </div>
      ) : (
        <ul className="border-env-line divide-env-line-soft divide-y rounded-sm border">
          {secrets.map((secret) => {
            const spec = secretTypeSpec(secret.type);
            const Icon = spec.icon;
            return (
              <li key={secret.id} className="hover:bg-env-cream-faint relative transition-colors">
                <div className="flex items-center gap-4 px-4 py-3.5 sm:px-5">
                  <span
                    aria-hidden="true"
                    className="border-env-line text-env-cream-mid flex size-8 shrink-0 items-center justify-center rounded-sm border"
                  >
                    <Icon size={15} strokeWidth={1.75} />
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <Link
                        href={`/vaults/${vault.id}/secrets/${secret.id}`}
                        className="env-no-theme text-env-cream truncate text-[14px] font-medium after:absolute after:inset-0"
                      >
                        {secret.label}
                      </Link>
                      <EnvBadge env={secret.environmentTag} />
                      <StatusBadge status={secret.status} />
                      {secret.expiringSoon && secret.expiresAt && (
                        <span className="env-num border-env-cream-dim text-env-cream-strong inline-flex h-5 items-center rounded-sm border border-dashed px-1.5 text-[10.5px]">
                          Expires {relativeDays(secret.expiresAt)}
                        </span>
                      )}
                    </div>
                    <div className="mt-1 flex flex-wrap items-center gap-1.5">
                      <span className="env-num text-env-cream-dim text-[11.5px]">{spec.label}</span>
                      {secret.tags.map((tag) => (
                        // Above the row link, so a chip filters instead of opening.
                        <span key={tag} className="relative z-10">
                          <TagChip
                            tag={tag}
                            onClick={() => !tags.includes(tag) && setTags([...tags, tag])}
                          />
                        </span>
                      ))}
                    </div>
                  </div>
                  <span className="env-num text-env-cream-dim hidden shrink-0 text-right text-[12px] sm:block">
                    {secret.expiresAt && secret.status !== "trashed" && (
                      <span
                        className={`block ${secret.status === "expired" ? "text-env-cream-strong" : ""}`}
                      >
                        {secret.status === "expired" ? "expired" : "expires"}{" "}
                        {relativeDays(secret.expiresAt)}
                      </span>
                    )}
                    v{secret.currentVersionNumber} · {formatDate(secret.updatedAt)}
                  </span>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
