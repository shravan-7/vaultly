"use client";

import { useId } from "react";
import Link from "next/link";
import { LoadError } from "@/components/app";
import { CopyButton } from "@/components/app/copy-button";
import { Loading } from "@/components/app/loading";
import { fieldError } from "@/components/secrets/hidden-values";
import { useRevealField, useSecretsAtHand } from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import type { SecretAtHand } from "@/types";

/** Two rows of favorites on a wide screen, and one of what was opened. */
const FAVORITES = 8;
const RECENT = 4;

/** Favorites and what you opened last (ADR-091), each a copy away. */
export function AtHand({ mayCopy }: { mayCopy: boolean }) {
  const { data, isLoadingError, refetch } = useSecretsAtHand();
  if (isLoadingError) return <LoadError what="your secrets" onRetry={() => void refetch()} />;
  if (!data) return <Loading className="bg-muted h-24 rounded-xl" />;
  const { favorites } = data;
  // A favorite is a line above already.
  const recent = data.recent.filter((r) => !favorites.some((f) => f.id === r.id));
  if (favorites.length + recent.length === 0) {
    return (
      <p className="text-muted-foreground text-base">
        The secrets you open show up here. Star one on its page to keep it here.
      </p>
    );
  }
  return (
    <div className="space-y-6">
      {favorites.length > 0 && (
        <Row title="Favorites" secrets={favorites.slice(0, FAVORITES)} mayCopy={mayCopy} />
      )}
      {recent.length > 0 && (
        <Row title="Recently opened" secrets={recent.slice(0, RECENT)} mayCopy={mayCopy} />
      )}
    </div>
  );
}

function Row({
  title,
  secrets,
  mayCopy,
}: {
  title: string;
  secrets: SecretAtHand[];
  mayCopy: boolean;
}) {
  const id = useId();
  return (
    <section aria-labelledby={id}>
      <h2 id={id} className="text-muted-foreground text-base font-medium tracking-normal">
        {title}
      </h2>
      <ul className="mt-2.5 grid gap-3 sm:grid-cols-[repeat(auto-fill,minmax(17rem,1fr))]">
        {secrets.map((s) => (
          <Item key={s.id} secret={s} mayCopy={mayCopy} />
        ))}
      </ul>
    </section>
  );
}

function Item({ secret: s, mayCopy }: { secret: SecretAtHand; mayCopy: boolean }) {
  const { mutateAsync: revealField } = useRevealField(s.vaultId, s.id);
  const spec = secretTypeSpec(s.type);
  // The one value that is the secret. A file, a key pair or a note has none to
  // paste somewhere, so it has no button.
  const field = spec.fields.find((f) => f.required && f.sensitive && !f.multiline);
  const Icon = spec.icon;
  return (
    <li className="border-border bg-card hover:border-field relative flex min-w-0 items-center gap-3 rounded-xl border py-3 pr-2 pl-3.5 transition-colors">
      <span
        aria-hidden="true"
        className="bg-muted text-muted-foreground flex size-9 shrink-0 items-center justify-center rounded-lg"
      >
        <Icon size={18} strokeWidth={1.75} />
      </span>
      <span className="min-w-0 flex-1">
        {/* The whole card is the link, but for the copy button on it. */}
        <Link
          href={`/vaults/${s.vaultId}/secrets/${s.id}`}
          className="text-foreground block truncate text-base font-semibold after:absolute after:inset-0 after:rounded-xl"
        >
          {s.label}
        </Link>
        <span className="text-muted-foreground block truncate text-sm">{s.vaultName}</span>
      </span>
      {mayCopy && field && (
        <CopyButton
          secret
          value={() => revealField(field.name)}
          what={`${field.label.toLowerCase()} of ${s.label}`}
          explain={fieldError}
          className="relative z-10"
        />
      )}
    </li>
  );
}
