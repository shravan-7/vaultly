import type { Metadata } from "next";
import Link from "next/link";
import { DemoReveal } from "@/components/marketing/demo-reveal";
import { PrimaryCta } from "@/components/marketing/cta-button";
import { CopyCommand } from "@/components/marketing/copy-command";
import { LICENSE_SPDX } from "@/lib/site";
import { getSourceUrl } from "@/lib/site-server";

export const metadata: Metadata = {
  title: {
    absolute: "Vaultly — Sealed credential sharing for engineering teams",
  },
  description:
    "Vaultly seals every credential in tamper-evident storage. AES-256-GCM encryption, approval-gated access, and an append-only audit trail that shows who opened what, when.",
};

const facts: Array<[string, string]> = [
  ["Cipher", "AES-256-GCM at rest"],
  ["Custody", "server-side keys"],
  ["Audit", "append-only ledger"],
  ["Tenancy", "workspace isolation"],
];

const selfHosted: Array<[string, string]> = [
  ["License", LICENSE_SPDX],
  ["Runs on", "Docker Compose"],
  ["Needs", "PostgreSQL · Redis · SMTP"],
  ["Master key", "held by your instance"],
  ["Feature limits", "none"],
  ["Your data", "never leaves your server"],
];

const install: Array<[cmd: string, note?: string]> = [
  ["git clone https://github.com/shravan-7/vaultly"],
  ["cd vaultly/deploy"],
  ["./init-env.sh vault.example.com"],
  ["docker compose up -d", "# postgres · redis · api · worker · web · caddy"],
];

const lifecycle: Array<{ step: string; title: string; line: string }> = [
  {
    step: "01",
    title: "Store",
    line: "A secret enters the vault and is sealed under AES-256-GCM before it is stored: one encrypted blob per version.",
  },
  {
    step: "02",
    title: "Grant",
    line: "A lead approves a request: whole-vault, or scoped and time-limited. Grants expire on their own.",
  },
  {
    step: "03",
    title: "Open",
    line: "A member retrieves; the value opens under supervision, re-seals itself, and the opening is logged first.",
  },
  {
    step: "04",
    title: "Share",
    line: "A link goes out cross-org with optional password and expiry; no account needed on the other end.",
  },
];

const pipeline = [
  {
    title: "Sealed at rest",
    line: "Sensitive fields become one encrypted JSONB blob per version: AES-256-GCM, application-layer, before storage.",
  },
  {
    title: "Keys stay home",
    line: "The master key is held by your instance. Never a vendor, never a cloud KMS you don't control.",
  },
  {
    title: "Logged before return",
    line: "An audit entry is written before the decrypted value leaves the server. Opening is a recorded act, not a side effect.",
  },
];

// Demo trail for the ledger section — synthetic data; the rendered
// "demonstration data" label is required (PRODUCT.md: no real-usage claims).
const ledger: Array<{
  time: string;
  actor: string;
  action: string;
  target: string;
  state: "sealed" | "opened" | "void";
}> = [
  { time: "09:41:07", actor: "m.okafor", action: "granted", target: "prod-db", state: "sealed" },
  {
    time: "09:52:31",
    actor: "r.singh",
    action: "retrieved",
    target: "prod-db v41",
    state: "opened",
  },
  {
    time: "10:03:18",
    actor: "r.singh",
    action: "access expired",
    target: "prod-db",
    state: "sealed",
  },
  {
    time: "11:20:44",
    actor: "m.okafor",
    action: "revoked",
    target: "stripe-webhook",
    state: "void",
  },
];

function LedgerRow({ row }: { row: (typeof ledger)[number] }) {
  return (
    <div className="border-border-subtle grid grid-cols-[7ch_1fr_auto] items-baseline gap-x-4 border-b py-2.5 font-mono text-[12.5px] tabular-nums last:border-b-0 sm:grid-cols-[7ch_9ch_1fr_auto]">
      <span className="text-faint">{row.time}</span>
      <span className="text-muted-foreground hidden sm:block">{row.actor}</span>
      <span className="text-muted-foreground min-w-0 truncate">
        <span className="sm:hidden">{row.actor} </span>
        <span className="text-foreground">{row.action}</span>
        <span> {row.target}</span>
      </span>
      <span
        className={`text-[11px] tracking-[0.14em] uppercase ${
          row.state === "void" ? "text-error" : row.state === "opened" ? "text-sage" : "text-faint"
        }`}
      >
        {row.state === "void" ? "void" : row.state === "opened" ? "opened" : "sealed"}
      </span>
    </div>
  );
}

export default async function HomePage() {
  const sourceUrl = await getSourceUrl();
  return (
    <main
      id="main"
      className="text-foreground min-h-screen bg-[radial-gradient(880px_420px_at_72%_12%,var(--sage-wash),transparent_62%),radial-gradient(600px_380px_at_18%_85%,var(--lav-wash),transparent_60%),var(--background)]"
    >
      {/* First viewport: the offer, and the one moment running live. */}
      <section className="border-border-subtle border-b">
        <div className="mx-auto max-w-6xl px-4 pt-16 pb-20 sm:px-6 sm:pt-24">
          <div className="grid items-center gap-14 lg:grid-cols-12 lg:gap-16">
            <div className="min-w-0 lg:col-span-6">
              <h1 className="max-w-[14ch] text-4xl leading-[1.06] font-semibold tracking-[-0.03em] text-balance sm:text-5xl lg:text-[3.6rem]">
                Your team&apos;s secrets, kept quietly.
              </h1>
              <p className="text-muted-foreground mt-6 max-w-[46ch] text-lg leading-relaxed">
                Vaultly seals credentials under AES-256-GCM on your own server. Access is approved
                by a person, opened for counted seconds, and logged forever. Nothing shouts — you
                just always know.
              </p>
              <div className="mt-10 flex flex-col gap-4 sm:flex-row sm:items-center">
                <PrimaryCta href="/signup">Start a vault</PrimaryCta>
                <Link
                  href="/security"
                  className="text-muted-foreground decoration-sage-line hover:text-foreground inline-flex h-12 items-center justify-center px-2 text-sm underline underline-offset-[6px] transition-colors sm:h-14"
                >
                  Read the security spec
                </Link>
                <Link
                  href="#install"
                  className="text-muted-foreground hover:text-foreground inline-flex h-12 items-center justify-center px-2 text-sm underline underline-offset-[6px] transition-colors sm:h-14"
                >
                  Self-host it
                </Link>
              </div>
              <p className="microcap mt-8">Open source · AGPL-3.0 · two minutes to first secret</p>
            </div>

            <div className="min-w-0 lg:col-span-6">
              <div className="relative mx-auto max-w-xl">
                <DemoReveal />
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Routing strip: the four facts. */}
      <section aria-label="Product facts" className="border-border-subtle bg-panel border-b">
        <div className="mx-auto max-w-6xl px-4 sm:px-6">
          <dl className="grid grid-cols-2 lg:grid-cols-4">
            {facts.map(([term, value], i) => (
              <div
                key={term}
                className={`border-border-subtle py-5 lg:px-6 lg:first:pl-0 lg:last:pr-0 ${
                  i < 2 ? "border-b lg:border-b-0" : ""
                } ${i % 2 === 0 ? "lg:border-r" : "lg:border-r"} lg:last:border-r-0`}
              >
                <dt className="microcap text-[11px]">{term}</dt>
                <dd className="text-foreground mt-1.5 font-mono text-[12.5px] tabular-nums">
                  {value}
                </dd>
              </div>
            ))}
          </dl>
        </div>
      </section>

      {/* The lifecycle, four moves. */}
      <section className="border-border-subtle border-b">
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[16ch] text-3xl font-semibold tracking-[-0.02em] text-balance lg:col-span-6">
              The secure path is the quiet path.
            </h2>
            <p className="text-muted-foreground max-w-[52ch] leading-relaxed lg:col-span-6">
              Four moves, no ceremony: store a secret, grant access, open it under supervision,
              share it outside. Every move lands in the ledger.
            </p>
          </div>
          <div className="mt-12 grid gap-4 sm:grid-cols-2">
            {lifecycle.map((entry) => (
              <div key={entry.step} className="border-border bg-card rounded-lg border p-6">
                <div className="flex items-baseline gap-3">
                  <span className="text-faint font-mono text-[11px] tracking-[0.2em] tabular-nums">
                    {entry.step}
                  </span>
                  <span className="text-foreground text-[15px] font-semibold tracking-[0.06em] uppercase">
                    {entry.title}
                  </span>
                </div>
                <p className="text-muted-foreground mt-3.5 max-w-[52ch] text-[14.5px] leading-relaxed">
                  {entry.line}
                </p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Evidence: the ledger. */}
      <section id="evidence" className="border-border-subtle bg-panel border-b">
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[14ch] text-3xl font-semibold tracking-[-0.02em] text-balance lg:col-span-6">
              Every open leaves a record.
            </h2>
            <p className="text-muted-foreground max-w-[52ch] leading-relaxed lg:col-span-6">
              The audit log is append-only: entries cannot be edited or deleted, by anyone. Grants,
              retrievals, expiries, and revocations all land here, addressed to the person who
              acted.
            </p>
          </div>
          <p className="microcap mt-6">Demonstration data, not a customer</p>
          <div className="border-border bg-card mt-8 rounded-lg border">
            <div className="border-border-subtle flex items-center justify-between border-b px-5 py-3">
              <span className="microcap text-[11px]">Custody log · prod-db</span>
              <span className="text-faint font-mono text-[12px] tabular-nums">recording</span>
            </div>
            <div className="px-5 py-1">
              {ledger.map((row) => (
                <LedgerRow key={`${row.time}-${row.target}`} row={row} />
              ))}
            </div>
            <div className="border-border-subtle border-t px-5 py-3">
              <span className="microcap">append-only · immutable · newest last</span>
            </div>
          </div>
        </div>
      </section>

      {/* Encryption pipeline. */}
      <section className="border-border-subtle border-b">
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[16ch] text-3xl font-semibold tracking-[-0.02em] text-balance lg:col-span-6">
              Sealed before it is stored.
            </h2>
            <p className="text-muted-foreground max-w-[52ch] leading-relaxed lg:col-span-6">
              Secrets are encrypted at the application layer before they ever reach the database,
              and decrypted only on an authorized retrieval. This is the actual pipeline, not a
              summary of it.
            </p>
          </div>
          <div className="mt-12 grid gap-4 lg:grid-cols-3">
            {pipeline.map((stage) => (
              <div key={stage.title} className="border-border bg-card rounded-lg border p-6">
                <h3 className="text-foreground text-[15px] font-semibold">{stage.title}</h3>
                <p className="text-muted-foreground mt-3 text-[14px] leading-relaxed">
                  {stage.line}
                </p>
              </div>
            ))}
          </div>
          <p className="text-sage mt-8 text-[13px]">
            encrypted before storage · on every stored version
          </p>
        </div>
      </section>

      {/* A quiet path forward, mid-scroll (mobile has no header CTA). */}
      <div className="border-border-subtle border-b py-8 text-center">
        <Link
          href="/signup"
          className="text-muted-foreground hover:text-foreground text-sm underline underline-offset-[6px] transition-colors"
        >
          Start a vault
        </Link>
      </div>

      {/* Open source: run it yourself. */}
      <section id="install" className="border-border-subtle bg-panel border-b">
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[16ch] text-3xl font-semibold tracking-[-0.02em] text-balance lg:col-span-6">
              Open source. Yours to run.
            </h2>
            <p className="text-muted-foreground max-w-[52ch] leading-relaxed lg:col-span-6">
              Vaultly runs on your own machine, with your own master key. No plans, no feature
              limits, no account with us: every feature, for every team, on the server you choose.
            </p>
          </div>
          <div className="mt-14 grid gap-10 lg:grid-cols-2">
            <dl className="border-border-subtle grid gap-x-10 border-t font-mono text-[12.5px] tabular-nums">
              {selfHosted.map(([term, value]) => (
                <div
                  key={term}
                  className="border-border-subtle flex items-baseline justify-between gap-6 border-b py-3"
                >
                  <dt className="text-muted-foreground">{term}</dt>
                  <dd className="text-foreground">{value}</dd>
                </div>
              ))}
            </dl>
            <div>
              <p className="microcap mb-3.5">Installation · two minutes to first secret</p>
              <div className="border-border bg-card rounded-lg border p-5 font-mono text-[12.5px] leading-loose tabular-nums">
                {install.map(([cmd, note]) => (
                  <div key={cmd} className="flex items-center gap-1">
                    <span className="text-faint shrink-0 select-none">$</span>
                    <span className={cmd.startsWith("git") ? "text-sage" : "text-foreground"}>
                      {cmd}
                    </span>
                    {note && <span className="text-faint hidden pl-2 sm:inline">{note}</span>}
                    <CopyCommand command={cmd} />
                  </div>
                ))}
              </div>
              <p className="text-muted-foreground mt-4 max-w-[44ch] text-[13.5px] leading-relaxed">
                One compose file, one script, your master key. Bring a domain for TLS (Caddy
                terminates it); everything else starts itself —{" "}
                <a
                  href={`${sourceUrl}/tree/main/deploy`}
                  className="decoration-sage-line text-foreground underline underline-offset-[4px]"
                >
                  the deploy directory
                </a>{" "}
                in the source has the smoke test to prove it.
              </p>
            </div>
          </div>
          <div className="mt-10">
            <a
              href={sourceUrl}
              className="border-border text-foreground hover:bg-muted inline-flex h-12 items-center justify-center rounded-lg border px-6 text-sm font-medium transition-colors"
            >
              Read the source
            </a>
          </div>
        </div>
      </section>

      {/* Close. */}
      <section className="bg-[radial-gradient(700px_300px_at_50%_0%,var(--sage-wash),transparent_68%)]">
        <div className="mx-auto max-w-6xl px-4 py-24 text-center sm:px-6 sm:py-28">
          <h2 className="mx-auto max-w-[20ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl">
            Quiet security, on your server.
          </h2>
          <p className="text-muted-foreground mx-auto mt-5 max-w-[44ch] leading-relaxed">
            Self-hosted, open source, sealed under your own key. From zero to first secret in two
            minutes. No plans, no limits — every feature, on the server you choose.
          </p>
          <div className="mt-10 flex flex-col items-center justify-center gap-4 sm:flex-row">
            <PrimaryCta href="/signup">Start a vault</PrimaryCta>
            <Link
              href="/signin"
              className="text-muted-foreground hover:text-foreground text-sm underline underline-offset-[6px] transition-colors"
            >
              Sign in
            </Link>
          </div>
        </div>
      </section>
    </main>
  );
}
