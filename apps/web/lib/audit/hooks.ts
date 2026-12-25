"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { nextPage } from "@/lib/every-page";
import { useServiceAccounts } from "@/lib/service-accounts/hooks";
import { isServiceAccountEmail, shownEmail } from "@/lib/service-accounts/identity";
import { useCurrentWorkspace, useMembers, workspaceScopedKey } from "@/lib/workspace/hooks";
import { auditService, type AuditFilters } from "@/services/audit";

/** The audit log, newest first, one cursor page at a time. */
export function useAuditLog(filters: AuditFilters) {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "audit", filters),
    queryFn: ({ pageParam }) => auditService.list(filters, pageParam),
    initialPageParam: "",
    getNextPageParam: (last) => (last.meta.hasMore ? last.meta.nextCursor : undefined),
    enabled: !!current,
  });
}

export function useAuditActors() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "audit-actors"),
    queryFn: () => auditService.actors(),
    enabled: !!current,
  });
}

/** The secrets whose values someone has had, a page at a time. */
export function useKnownSecrets(personId: string) {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "audit-known", personId),
    queryFn: ({ pageParam }) => auditService.knownSecrets(personId, pageParam),
    initialPageParam: 1,
    getNextPageParam: (last) => nextPage(last.meta),
    enabled: !!current,
    // Changed on other pages, by other people: look again each visit.
    refetchOnMount: "always",
  });
}

/** Take a secret off someone's list; refreshes the list. */
export function useMarkKnownSecretDone(personId: string) {
  const { current } = useCurrentWorkspace();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (secretId: string) => auditService.markKnownSecretDone(personId, secretId),
    onSuccess: () =>
      queryClient.invalidateQueries({
        queryKey: workspaceScopedKey(current?.id, "audit-known", personId),
      }),
  });
}

/**
 * Names for the log's people. Someone who left is still their address.
 *
 * People choose their names, so one can pass for another's or for Vaultly's.
 * Wherever a name says who did something, `withEmail` or the address goes with
 * it; a short list may leave it out when `useTellingEmail` has none.
 */
export function useNameOf(): (id: string | null, email: string) => string {
  const { current } = useCurrentWorkspace();
  const { data: members } = useMembers(current?.id);
  const { data: accounts } = useServiceAccounts();
  const names = new Map([
    ...(members ?? []).map((m) => [m.userId, m.fullName] as const),
    ...(accounts ?? []).map((a) => [a.id, a.name] as const),
  ]);
  return (id, email) =>
    (id && names.get(id)) ||
    (isServiceAccountEmail(email) ? "A service account" : email) ||
    "Vaultly";
}

/**
 * The address to show beside a name in a short list, or "" when the name can't
 * be taken for another's (`isUnmistakable`). A service account always says it's one.
 */
export function useTellingEmail(): (id: string | null, email: string) => string {
  const { current } = useCurrentWorkspace();
  const { data: members } = useMembers(current?.id);
  const { data: accounts } = useServiceAccounts();
  const named = [
    ...(members ?? []).map((m) => [m.userId, m.fullName] as const),
    ...(accounts ?? []).map((a) => [a.id, a.name] as const),
  ];
  return (id, email) =>
    id && (isServiceAccountEmail(email) || !isUnmistakable(id, named)) ? shownEmail(email) : "";
}

/** Names the app itself gives someone, or that read as if it did. */
const RESERVED = [
  "Vaultly",
  "System",
  "Someone",
  "You",
  "A service account",
  "Service account",
  "Deleted user",
  "Share link recipient",
];

/** The name with the letters that look alike made one, to compare by. */
const looksLike = (name: string) =>
  name
    .normalize("NFKD")
    .toLowerCase()
    .replace(/[^a-z]/g, "")
    .replace(/[ijl]/g, "l")
    .replace(/rn/g, "m")
    .replace(/vv/g, "w")
    .replace(/cl/g, "d");

const reserved = new Set(RESERVED.map(looksLike));

/** Letters a to z, with or without accents, and what joins them in a name. */
const plainName = (name: string) => /^[a-z][a-z\p{Mn} .'’-]*$/iu.test(name.normalize("NFKD"));

/**
 * Whether the person's name can only be theirs, among everyone's here. When in
 * doubt it can't: other alphabets have letters that look like these, and digits
 * and an @ can pass for a letter or an address, so those names keep theirs.
 */
export function isUnmistakable(id: string, named: (readonly [string, string])[]): boolean {
  const name = named.find(([other]) => other === id)?.[1];
  // Someone who left goes by their address already.
  if (!name) return true;
  const same = looksLike(name);
  return (
    plainName(name) &&
    !reserved.has(same) &&
    !named.some(([other, theirs]) => other !== id && looksLike(theirs) === same)
  );
}

/** "Ada (ada@example.com)": a name nobody else can have. */
export function withEmail(name: string, email: string): string {
  const shown = shownEmail(email);
  return !shown || name === shown ? name : `${name} (${shown})`;
}
