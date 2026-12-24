"use client";

import Link from "next/link";
import { LoadError } from "@/components/app";
import { CopyButton } from "@/components/app/copy-button";
import { Loading } from "@/components/app/loading";
import { fieldError } from "@/components/secrets/hidden-values";
import { useRevealField, useSecretsAtHand } from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import type { SecretAtHand } from "@/types";
import { Card, CardNote, CardRow, cardList } from "./card";

/** How many of each are drawn; favorites can be many. */
const SHOWN = 6;

/** Favorites and what you opened last (ADR-091), each a copy away. */
export function AtHand({ mayCopy }: { mayCopy: boolean }) {
  const { data, isLoadingError, refetch } = useSecretsAtHand();
  const list = (secrets: SecretAtHand[] | undefined, none: string) =>
    isLoadingError ? (
      <LoadError what="your secrets" onRetry={() => void refetch()} />
    ) : !secrets ? (
      <Loading className="bg-muted h-24 rounded-lg" />
    ) : secrets.length === 0 ? (
      <CardNote>{none}</CardNote>
    ) : (
      <ul className={cardList}>
        {secrets.slice(0, SHOWN).map((s) => (
          <Row key={s.id} secret={s} mayCopy={mayCopy} />
        ))}
      </ul>
    );
  return (
    <>
      <Card title="Favorites">
        {list(data?.favorites, "Star a secret on its page to keep it here.")}
      </Card>
      <Card title="Recently opened">
        {list(data?.recent, "The secrets you open show up here.")}
      </Card>
    </>
  );
}

function Row({ secret: s, mayCopy }: { secret: SecretAtHand; mayCopy: boolean }) {
  const { mutateAsync: revealField } = useRevealField(s.vaultId, s.id);
  // The one value that is the secret. A file, a key pair or a note has none to
  // paste somewhere, so it has no button.
  const field = secretTypeSpec(s.type).fields.find(
    (f) => f.required && f.sensitive && !f.multiline,
  );
  return (
    <CardRow
      title={<Link href={`/vaults/${s.vaultId}/secrets/${s.id}`}>{s.label}</Link>}
      detail={s.vaultName}
      actions={
        mayCopy &&
        field && (
          <CopyButton
            secret
            value={() => revealField(field.name)}
            what={`${field.label.toLowerCase()} of ${s.label}`}
            explain={fieldError}
          />
        )
      }
    />
  );
}
