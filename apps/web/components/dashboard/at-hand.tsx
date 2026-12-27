import { useId } from "react";
import { Link } from "@/components/link";
import { LoadError } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { CopySecret } from "@/components/secrets/copy-secret";
import { useSecretsAtHand } from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import type { SecretAtHand } from "@/types";

/** Numbers that fill whole rows of two and of three. */
const FAVORITES = 12;
const RECENT = 6;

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
  const spec = secretTypeSpec(s.type);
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
          title={s.label}
          className="text-foreground block truncate text-base font-semibold after:absolute after:inset-0 after:rounded-xl"
        >
          {s.label}
        </Link>
        <span className="text-muted-foreground block truncate text-sm">{s.vaultName}</span>
      </span>
      {mayCopy && (
        <span className="relative z-10">
          <CopySecret secret={s} />
        </span>
      )}
    </li>
  );
}
