"use client";

import type { ReactNode } from "react";
import { LoadError, Person } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { sentence } from "@/components/audit/sentence";
import { Card, CardLink, CardNote, cardList } from "@/components/dashboard/card";
import { auditLogHref } from "@/lib/audit/filters";
import { useAuditLog, useNameOf } from "@/lib/audit/hooks";
import { count, formatDate, formatDateTime } from "@/lib/format";
import { secretTypeSpec } from "@/lib/secrets/types";
import { shownEmail } from "@/lib/service-accounts/identity";
import { useVaultAccess } from "@/lib/vaults/hooks";
import type { Secret, Vault } from "@/types";
import { EnvBadge, StatusBadge, TagChip } from "./badges";

const SHOWN = 5;

/** What's known about a secret besides its values. */
export function SecretFacts({ secret, overdue }: { secret: Secret; overdue: boolean }) {
  return (
    <Card title="Details">
      <dl className="divide-border-subtle divide-y text-[13px]">
        <Fact name="Type">{secretTypeSpec(secret.type).label}</Fact>
        {secret.environmentTag !== "other" && (
          <Fact name="Environment">
            <EnvBadge env={secret.environmentTag} />
          </Fact>
        )}
        {secret.status !== "active" && (
          <Fact name="Status">
            <StatusBadge status={secret.status} />
          </Fact>
        )}
        <Fact name="Version">{secret.currentVersionNumber}</Fact>
        {secret.expiresAt && (
          <Fact name={secret.status === "expired" ? "Expired" : "Expires"}>
            {formatDate(secret.expiresAt)}
          </Fact>
        )}
        {secret.rotationDueAt && !overdue && (
          <Fact name="Change by">{formatDate(secret.rotationDueAt)}</Fact>
        )}
        <Fact name="Last changed">{formatDateTime(secret.updatedAt)}</Fact>
        <Fact name="Created">{formatDate(secret.createdAt)}</Fact>
        {secret.tags.length > 0 && (
          <Fact name="Tags">
            <span className="flex flex-wrap justify-end gap-1.5">
              {secret.tags.map((tag) => (
                <TagChip key={tag} tag={tag} />
              ))}
            </span>
          </Fact>
        )}
      </dl>
    </Card>
  );
}

function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 py-2">
      <dt className="text-muted-foreground shrink-0">{name}</dt>
      <dd className="text-foreground min-w-0 text-right break-words">{children}</dd>
    </div>
  );
}

/** Who can open the secret: whoever can open its vault. For owners and admins. */
export function WhoCanOpen({ vault }: { vault: Vault }) {
  const { data, isPending, isLoadingError, refetch } = useVaultAccess(vault.id, true);
  // Someone with a grant of their own and one through a group is one person.
  const people = data
    ? [
        ...new Map(
          [...data.fullAccess, ...data.grants].map((p) => [
            p.userId,
            { id: p.userId, name: p.fullName, email: p.email, role: p.role },
          ]),
        ).values(),
      ]
    : [];
  return (
    <Card
      title="Who can open it"
      aside={<CardLink href={`/vaults/${vault.id}?tab=access`}>Manage</CardLink>}
    >
      {isPending ? (
        <Loading className="bg-muted h-24 rounded-lg" />
      ) : isLoadingError ? (
        <LoadError what="who can open it" onRetry={() => void refetch()} />
      ) : (
        <>
          <ul className="space-y-3 py-1">
            {people.slice(0, SHOWN).map((p) => (
              <li key={p.id}>
                <Person name={p.name} email={shownEmail(p.email)}>
                  {p.role}
                </Person>
              </li>
            ))}
          </ul>
          {people.length > SHOWN && (
            <p className="text-muted-foreground mt-3 text-[13px]">
              and {count(people.length - SHOWN, "more person", "more people")}
            </p>
          )}
        </>
      )}
    </Card>
  );
}

/** What was last done with the secret. For those who can read the audit log. */
export function SecretActivity({ secretId }: { secretId: string }) {
  const { data, isPending, isLoadingError, refetch } = useAuditLog({ resourceId: secretId });
  const nameOf = useNameOf();
  const recent = (data?.pages[0]?.entries ?? []).slice(0, SHOWN);
  return (
    <Card
      title="Recent activity"
      aside={<CardLink href={auditLogHref({ itemId: secretId })}>All of it</CardLink>}
    >
      {isPending ? (
        <Loading className="bg-muted h-24 rounded-lg" />
      ) : isLoadingError ? (
        <LoadError what="recent activity" onRetry={() => void refetch()} />
      ) : recent.length === 0 ? (
        <CardNote>Nothing yet.</CardNote>
      ) : (
        <ul className={cardList}>
          {recent.map((e) => (
            <li key={e.id} className="py-2 text-[13px]">
              <p className="break-words">
                <span className="text-foreground font-medium">
                  {nameOf(e.actorId, e.actorEmail)}
                </span>{" "}
                <span className="text-muted-foreground">
                  {sentence(e).before} it{sentence(e).after}
                </span>
              </p>
              <time dateTime={e.createdAt} className="text-faint">
                {formatDateTime(e.createdAt)}
              </time>
              {e.actorId && (
                <span className="text-faint break-words"> · {shownEmail(e.actorEmail)}</span>
              )}
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
