"use client";

import { useState } from "react";
import Link from "next/link";
import { KeyRound, ShieldCheck } from "lucide-react";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  PageHeader,
  buttonStyles,
  fieldStyles,
  labelStyles,
} from "@/components/app";
import { Loading } from "@/components/app/loading";
import { NoPermission } from "@/components/app/no-permission";
import { ShowMore } from "@/components/app/show-more";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { useUrlState } from "@/hooks/use-url-state";
import {
  useNameOf,
  useAuditActors,
  useKnownSecrets,
  useMarkKnownSecretDone,
  withEmail,
} from "@/lib/audit/hooks";
import { useSession } from "@/lib/auth/session";
import { formatDate } from "@/lib/format";
import { secretTypeSpec } from "@/lib/secrets/types";
import { can } from "@/lib/workspace/permissions";
import type { KnownSecret } from "@/types";

/** The page listing what one person knows. */
export const knownSecretsHref = (personId: string) => `/audit-log/known?person=${personId}`;

const parse = (params: URLSearchParams) => params.get("person") ?? "";
const serialize = (person: string) => new URLSearchParams(person ? { person } : {});

/**
 * KnownSecretsView - every secret whose value someone has had (ADR-087)
 *
 * For the day someone leaves: change these. A secret is done once every
 * secret value in it is new, so the list ticks itself off.
 */
export function KnownSecretsView() {
  const [person, setPerson] = useUrlState(parse, serialize);
  return (
    <div className="mx-auto max-w-6xl">
      <WorkspaceGate>
        {(workspace) =>
          can(workspace.role, "view_audit") ? (
            <>
              <PageHeader
                title="What someone knows"
                description="Every secret a person or service account has opened, written, shared or exported, as far back as the audit log goes. When they leave, change these where they're used, then here."
              />
              <PersonPicker person={person} onPick={setPerson} />
              {person && <Secrets key={person} person={person} />}
            </>
          ) : (
            <NoPermission page what="What someone knows" who="admins and the owner" />
          )
        }
      </WorkspaceGate>
    </div>
  );
}

function PersonPicker({ person, onPick }: { person: string; onPick: (id: string) => void }) {
  const { data: actors = [] } = useAuditActors();
  const nameOf = useNameOf();
  return (
    <div className="mt-8 max-w-sm">
      <label htmlFor="known-person" className={labelStyles}>
        Who
      </label>
      <select
        id="known-person"
        value={person}
        onChange={(e) => onPick(e.target.value)}
        className={`${fieldStyles} mt-2`}
      >
        <option value="">Choose someone</option>
        {actors.map((a) => (
          <option key={a.id} value={a.id}>
            {withEmail(nameOf(a.id, a.email), a.email)}
          </option>
        ))}
        {/* Someone who never did anything isn't in the log. */}
        {person && !actors.some((a) => a.id === person) && (
          <option value={person}>Not in the audit log</option>
        )}
      </select>
    </div>
  );
}

function Secrets({ person }: { person: string }) {
  // Someone else has to sign off what you know.
  const own = useSession().user?.id === person;
  const query = useKnownSecrets(person);
  const markDone = useMarkKnownSecretDone(person);
  const [marking, setMarking] = useState<KnownSecret | null>(null);
  if (query.isPending)
    return <Loading className="border-border bg-card mt-8 h-40 rounded-xl border" />;
  if (query.isLoadingError) {
    return (
      <div className="mt-8">
        <LoadError what="the secrets" onRetry={() => void query.refetch()} />
      </div>
    );
  }
  const secrets = query.data.pages.flatMap((p) => p.secrets);
  const meta = query.data.pages[0]?.meta;
  if (!meta || secrets.length === 0) {
    return (
      <div className="mt-8">
        <EmptyState
          icon={KeyRound}
          title="No secrets"
          description="The audit log has no value they opened, wrote, shared or exported."
        />
      </div>
    );
  }
  return (
    <section aria-label="Secrets they know" className="mt-8">
      <p role="status" className="text-foreground flex items-center gap-2 text-[14px]">
        {meta.toChange === 0 && (
          <ShieldCheck size={16} strokeWidth={1.75} className="text-sage" aria-hidden="true" />
        )}
        {meta.toChange === 0
          ? "Nothing left to change."
          : `${meta.toChange} of ${meta.total} still ${meta.toChange === 1 ? "has" : "have"} the value they knew.`}
      </p>
      <ul className="border-border bg-card divide-border-subtle mt-4 divide-y rounded-xl border">
        {secrets.map((s) => (
          <Row key={s.id} secret={s} {...(own ? {} : { onMarkDone: () => setMarking(s) })} />
        ))}
      </ul>
      <ShowMore query={query} />
      <ConfirmDialog
        open={marking !== null}
        onOpenChange={(open) => !open && setMarking(null)}
        title={`Mark ${marking?.label ?? "this secret"} as done?`}
        description="For when nothing is left to change: what's still the same isn't secret, or it's no longer used. The audit log keeps that you said so."
        confirmLabel="Mark as done"
        onConfirm={async () => {
          if (marking) await markDone.mutateAsync(marking.id);
        }}
      />
    </section>
  );
}

function Row({ secret: s, onMarkDone }: { secret: KnownSecret; onMarkDone?: () => void }) {
  const settled = s.changed || s.markedDone;
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 sm:px-5">
      <div className="min-w-0 flex-1 basis-56">
        {s.vaultTrashed ? (
          <p className="text-foreground truncate text-[14px] font-medium">{s.label}</p>
        ) : (
          <Link
            href={`/vaults/${s.vaultId}/secrets/${s.id}`}
            className="text-foreground block truncate text-[14px] font-medium"
          >
            {s.label}
          </Link>
        )}
        <p className="text-muted-foreground mt-0.5 truncate text-[13px]">
          {secretTypeSpec(s.type).label} in {s.vaultName}
          {s.vaultTrashed ? ", a vault in the trash" : s.trashed && ", in the trash"}
        </p>
      </div>
      <p className="text-muted-foreground text-[13px]">
        Last had it <time dateTime={s.knownAt}>{formatDate(s.knownAt)}</time>
      </p>
      <span
        className={`w-24 text-right text-[13px] font-medium ${settled ? "text-sage" : "text-warning"}`}
      >
        {s.changed ? "Changed" : s.markedDone ? "Marked done" : "To change"}
      </span>
      {!settled && onMarkDone && (
        <button
          type="button"
          className={buttonStyles.ghost}
          aria-label={`Mark ${s.label} as done`}
          onClick={onMarkDone}
        >
          Mark as done
        </button>
      )}
    </li>
  );
}
