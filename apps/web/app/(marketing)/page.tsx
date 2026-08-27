import type { Metadata } from "next";
import Link from "next/link";
import { Certificate, SealButton } from "@/components/marketing";

export const metadata: Metadata = {
  title: {
    default: "Vaultly - Sealed credential sharing for engineering teams",
    template: "%s | Vaultly",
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

const lifecycle: Array<{ step: string; title: string; line: string }> = [
  {
    step: "01",
    title: "Store",
    line: "A secret enters the vault and is sealed under AES-256-GCM before it is stored.",
  },
  {
    step: "02",
    title: "Grant",
    line: "A lead approves a request — whole-vault, or scoped and time-limited.",
  },
  {
    step: "03",
    title: "Open",
    line: "A member retrieves; the value opens on a sheet, and the opening is logged first.",
  },
  {
    step: "04",
    title: "Share",
    line: "A link goes out cross-org with optional password and TTL — no account needed.",
  },
];

// Demo trail for the ledger section — synthetic data; the rendered
// "Demonstration data" label is required (PRODUCT.md: no real-usage claims).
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
    <div className="env-num border-env-line-soft grid grid-cols-[7ch_1fr_auto] items-baseline gap-x-4 border-b py-2.5 text-[13px] sm:grid-cols-[7ch_9ch_1fr_auto]">
      <span className="text-env-cream-dim">{row.time}</span>
      <span className="text-env-cream-mid hidden sm:block">{row.actor}</span>
      <span className="min-w-0 truncate">
        <span className="text-env-cream-mid sm:hidden">{row.actor} </span>
        <span className="text-env-cream">{row.action}</span>
        <span> {row.target}</span>
      </span>
      {row.state === "void" ? (
        <span className="env-stamp px-2 py-0.5 text-[9px] leading-none">void</span>
      ) : (
        <span className={row.state === "opened" ? "text-env-indigo-bright" : "text-env-cream-mid"}>
          {row.state === "opened" ? "◉ unsealed" : "● sealed"}
        </span>
      )}
    </div>
  );
}

export default function HomePage() {
  return (
    <main id="main" className="env-surface env-hatch font-grotesk text-env-cream min-h-screen">
      {/* First viewport: offer + the sealed transfer, torn open */}
      <section className="border-env-line relative overflow-hidden border-b">
        <div className="mx-auto max-w-7xl px-4 pt-16 pb-20 sm:px-6 sm:pt-24 lg:px-8">
          <div className="grid items-center gap-16 lg:grid-cols-12 lg:gap-10">
            <div className="min-w-0 lg:col-span-6">
              <p className="env-postmark">sealed credential registry</p>
              <h1 className="mt-8 max-w-[13ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl lg:text-[3.6rem]">
                Every secret ships sealed.
              </h1>
              <p className="text-env-cream-mid mt-6 max-w-[46ch] text-lg leading-relaxed">
                Vaultly stores your team&apos;s credentials under tamper-evident encryption. Access
                is granted by a person, logged forever, revocable in one click. If a secret is
                opened, you see the evidence.
              </p>
              <div className="mt-10 flex flex-col gap-4 sm:flex-row sm:items-center">
                <SealButton href="/signup">Start a vault — free</SealButton>
                <Link
                  href="/security"
                  className="text-env-cream-mid decoration-env-indigo-line hover:text-env-cream inline-flex h-14 items-center justify-center px-6 text-sm underline underline-offset-[6px] transition-colors"
                >
                  Read the security spec
                </Link>
              </div>
              <p className="env-label mt-8">Free plan · no card · two minutes to first secret</p>
            </div>

            <div className="min-w-0 lg:col-span-6">
              <div className="relative mx-auto max-w-xl">
                <div className="env-hatch-strong env-shadow-paper border-env-line relative rounded-sm border p-1.5">
                  <div className="border-env-line-soft rounded-sm border">
                    <div className="border-env-line-soft flex flex-col gap-2 border-b px-5 py-3 sm:flex-row sm:items-center sm:justify-between sm:gap-3">
                      <span className="env-postmark">registry · prod-db · v41</span>
                      <span className="env-num text-env-cream-dim text-[11px]">
                        EXP 2026-11-30 · demonstration
                      </span>
                    </div>

                    <div className="env-perf h-3.5" aria-hidden="true" />

                    <div className="env-torn-top m-5 mt-0">
                      <div className="env-cream-field env-reveal relative rounded-sm">
                        <div className="px-5 py-4">
                          <div className="flex flex-col gap-1 sm:flex-row sm:items-baseline sm:justify-between sm:gap-4">
                            <span className="env-num text-env-ink text-sm">DATABASE_URL</span>
                            <span className="env-num text-env-ink-mid text-xs">
                              opened by r.singh · grant #4108
                            </span>
                          </div>
                          <div className="env-num text-env-indigo mt-2 truncate text-[13px] tracking-tight">
                            postgres://vault:•••••••••@db-prod-3.internal:5432/••••
                          </div>
                          <div className="border-env-cream-line mt-3 flex flex-col gap-1.5 border-t pt-3 sm:flex-row sm:items-center sm:justify-between">
                            <span className="env-num text-env-ink-mid text-[10px] tracking-[0.18em] uppercase">
                              decrypted view · expires in 4h
                            </span>
                            <span className="env-num text-env-red-ink text-[10px]">
                              ⬤ opening logged
                            </span>
                          </div>
                        </div>
                      </div>
                    </div>

                    <div className="border-env-line-soft border-t px-5 py-3">
                      <div className="env-num text-env-cream-dim flex flex-col gap-1 text-[10px] tracking-[0.18em] uppercase sm:flex-row sm:items-center sm:justify-between">
                        <span>Sealed 09:41 · Opened 09:52 · 1 view</span>
                        <span className="text-env-indigo-bright">evidence intact</span>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Routing strip: the four facts, as a manifest band */}
      <section aria-label="Product facts" className="border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
          <dl className="grid grid-cols-2 lg:grid-cols-4">
            {facts.map(([term, value]) => (
              <div
                key={term}
                className="border-env-line-soft border-b py-5 lg:border-r lg:border-b-0 lg:px-6 lg:first:pl-0 lg:last:border-r-0 lg:last:pr-0"
              >
                <dt className="env-num text-env-cream-dim text-[10px] tracking-[0.2em] uppercase">
                  {term}
                </dt>
                <dd className="env-num text-env-cream mt-1.5 text-[12.5px]">{value}</dd>
              </div>
            ))}
          </dl>
        </div>
      </section>

      {/* The lifecycle, written as ledger rows — the product's loop */}
      <section className="border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[16ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl lg:col-span-6">
              The secure path is the fast path.
            </h2>
            <p className="text-env-cream-mid max-w-[52ch] leading-relaxed lg:col-span-6">
              Four moves, no ceremony: store a secret, grant access, open it under supervision,
              share it outside. Every move lands in the ledger.
            </p>
          </div>
          <ol className="border-env-line mt-12 border-t">
            {lifecycle.map((entry) => (
              <li key={entry.step} className="border-env-line-soft border-b py-6 last:border-b-0">
                <div className="grid gap-2 sm:grid-cols-[5ch_13ch_1fr] sm:items-baseline sm:gap-8">
                  <span className="env-num text-env-cream-dim text-[11px] tracking-[0.22em]">
                    {entry.step}
                  </span>
                  <span className="env-num text-env-cream text-[13px] font-medium tracking-[0.1em] uppercase">
                    {entry.title}
                  </span>
                  <p className="text-env-cream-mid max-w-[56ch] text-[15px] leading-relaxed">
                    {entry.line}
                  </p>
                </div>
              </li>
            ))}
          </ol>
        </div>
      </section>

      {/* The leak, as an opened channel */}
      <section className="border-env-line bg-env-ink-2 border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid items-center gap-14 lg:grid-cols-2">
            <div>
              <h2 className="max-w-[16ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl">
                A secret in a chat channel is an opened envelope.
              </h2>
              <p className="text-env-cream-mid mt-5 max-w-[44ch] leading-relaxed">
                Once a credential lands in chat, a spreadsheet, or an email thread, it is
                searchable, forwardable, and yours forever. There is no log, no expiry, and no
                taking it back.
              </p>
              <ul className="mt-8 space-y-3">
                {[
                  "Searchable forever, in everyone's history",
                  "Forwardable by anyone who can read it",
                  "No expiry, no revocation, no log",
                ].map((line) => (
                  <li key={line} className="flex items-baseline gap-3">
                    <span aria-hidden className="env-num text-env-red-ink">
                      ✕
                    </span>
                    <span className="text-env-cream-strong text-[15px]">{line}</span>
                  </li>
                ))}
              </ul>
            </div>

            <div className="env-cream-field env-shadow-paper-soft relative rounded-sm p-1.5">
              <div className="border-env-cream-line rounded-sm border">
                <div className="border-env-cream-line flex items-center justify-between border-b px-4 py-2.5">
                  <span className="env-num text-env-ink-mid text-[10px] tracking-[0.18em] uppercase">
                    #deploy-scripts · demonstration
                  </span>
                  <span className="env-num text-env-red-ink text-[10px]">
                    everyone can read this
                  </span>
                </div>
                <div className="space-y-4 px-4 py-5">
                  <div className="env-num text-[13px] leading-relaxed">
                    <span className="text-env-ink-mid">10:02 </span>
                    <span className="font-semibold">d.moreau </span>
                    <span className="text-env-ink-strong">
                      can someone drop the prod db url here? deploying now
                    </span>
                  </div>
                  <div className="env-num border-env-cream-line bg-env-cream-2 rounded-sm border p-3 text-[13px] leading-relaxed">
                    <span className="text-env-ink-mid">10:04 </span>
                    <span className="font-semibold">j.almeida </span>
                    <span className="text-env-ink-strong break-all">
                      postgres://vault:hunter2@db-prod-3…
                    </span>
                    <div className="border-env-cream-line text-env-red-ink mt-2 border-t pt-2 text-[11px]">
                      forwardable · searchable · never expires · no log
                    </div>
                  </div>
                  <div className="env-num text-[13px]">
                    <span className="text-env-ink-mid">10:05 </span>
                    <span className="font-semibold">d.moreau </span>
                    <span className="text-env-ink-strong">ty 🙏</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Evidence: the ledger */}
      <section id="evidence" className="env-hatch border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[14ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl lg:col-span-6">
              Every open leaves a record.
            </h2>
            <p className="text-env-cream-mid max-w-[52ch] leading-relaxed lg:col-span-6">
              The audit log is append-only: entries cannot be edited or deleted, by anyone. Grants,
              retrievals, expiries, and revocations all land here, addressed to the person who
              acted.
            </p>
          </div>
          <p className="env-label mt-6">Demonstration data, not a customer</p>
          <div className="bg-env-ink-mid border-env-line mt-10 rounded-sm border">
            <div className="border-env-line-soft flex items-center justify-between border-b px-5 py-3">
              <span className="env-label">Audit ledger · prod-db</span>
              <span className="env-num text-env-cream-dim flex items-center gap-2 text-[11px]">
                <span className="bg-env-indigo-bright inline-block size-1.5 rounded-full" />
                live format
              </span>
            </div>
            <div className="px-5 py-1">
              {ledger.map((row) => (
                <LedgerRow key={`${row.time}-${row.target}`} row={row} />
              ))}
            </div>
            <div className="border-env-line-soft border-t px-5 py-3">
              <span className="env-num text-env-cream-mid text-[10px] tracking-[0.18em] uppercase">
                append-only · immutable · newest last
              </span>
            </div>
          </div>
        </div>
      </section>

      {/* Encryption pipeline */}
      <section className="border-env-line bg-env-ink-2 border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid items-center gap-14 lg:grid-cols-2">
            <div className="env-cream-field env-shadow-paper-soft rounded-sm p-1.5">
              <div className="border-env-cream-line rounded-sm border px-5 py-5">
                <div className="env-num space-y-3 text-[12.5px] leading-relaxed">
                  <div className="flex items-baseline gap-3">
                    <span className="text-env-ink-dim w-4">1</span>
                    <span className="text-env-ink-strong">plaintext arrives over TLS</span>
                  </div>
                  <div className="flex items-baseline gap-3">
                    <span className="text-env-ink-dim w-4">2</span>
                    <span className="text-env-ink-strong">
                      nonce = random(12){" "}
                      <span className="text-env-ink-mid">{"// unique, per operation"}</span>
                    </span>
                  </div>
                  <div className="flex items-baseline gap-3">
                    <span className="text-env-ink-dim w-4">3</span>
                    <span className="text-env-ink-strong">
                      ciphertext = AES-256-GCM(key, nonce, plaintext)
                    </span>
                  </div>
                  <div className="flex items-baseline gap-3">
                    <span className="text-env-ink-dim w-4">4</span>
                    <span className="text-env-ink-strong">
                      store base64(nonce ‖ ciphertext), one blob per version
                    </span>
                  </div>
                  <div className="text-env-ink-mid border-env-cream-line mt-4 border-t pt-3 text-[11px]">
                    key lives in the server environment · GCM auth tag certifies integrity · every
                    retrieval is logged before decryption returns
                  </div>
                </div>
              </div>
            </div>

            <div>
              <h2 className="max-w-[16ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl">
                Sealed before it is stored.
              </h2>
              <p className="text-env-cream-mid mt-5 max-w-[44ch] leading-relaxed">
                Secrets are encrypted at the application layer before they ever reach the database,
                and decrypted only on an authorized retrieval. This is the actual pipeline, not a
                summary of it.
              </p>
              <div className="mt-8 inline-flex items-center gap-3">
                <span className="env-num border-env-indigo-line text-env-indigo-bright rounded-sm border px-2.5 py-1 text-[10px] tracking-[0.18em] uppercase">
                  stamped: encrypted at rest
                </span>
                <span className="env-num text-env-cream-dim text-[11px]">
                  on every stored version
                </span>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Plans, as stamped certificates */}
      <section className="border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[16ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl lg:col-span-6">
              Two certificates. One is free.
            </h2>
            <p className="text-env-cream-mid max-w-[52ch] leading-relaxed lg:col-span-6">
              The free plan is a complete vault — one vault, twenty secrets, five members, and the
              full audit log. Pro lifts the limits when the team grows past them.
            </p>
          </div>
          <div className="mt-14 grid gap-6 lg:grid-cols-2">
            <Certificate
              tier="free"
              tagline="for solo vaults and small teams"
              price="$0"
              priceNote="forever"
              limits={[
                ["Vaults", "1"],
                ["Secrets per vault", "20"],
                ["Members", "5"],
                ["Version retention", "30 days"],
                ["Cross-org share links", "3 active"],
                ["Audit history", "30 days"],
                ["Exports", "2 / month"],
                ["Trash window", "7 days"],
              ]}
              cta={{ href: "/signup", label: "Tear off a free vault" }}
            />
            <Certificate
              tier="pro"
              tagline="for orgs that run on their secrets"
              price="Pro"
              priceNote="no metered limits"
              limits={[
                ["Vaults", "unlimited"],
                ["Secrets per vault", "unlimited"],
                ["Members", "unlimited"],
                ["Version retention", "unlimited"],
                ["Cross-org share links", "unlimited"],
                ["Audit history", "unlimited"],
                ["Exports", "unlimited"],
                ["Trash window", "30 days"],
                ["Admin 2FA", "mandatory"],
              ]}
              cta={{ href: "/pricing", label: "Upgrade to Pro" }}
            />
          </div>
          <p className="env-label mt-8">Billing ships with launch · upgrade UI only today</p>
        </div>
      </section>

      {/* Close */}
      <section className="relative overflow-hidden">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="env-hatch-strong border-env-line relative overflow-hidden rounded-sm border px-6 py-16 text-center sm:px-12">
            <h2 className="mx-auto max-w-[20ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl">
              Seal the next secret you share.
            </h2>
            <p className="text-env-cream-mid mx-auto mt-5 max-w-[44ch] leading-relaxed">
              Two minutes to a working vault. Free, no card, and the audit log starts recording from
              your first secret.
            </p>
            <div className="mt-10 flex flex-col items-center justify-center gap-4 sm:flex-row">
              <SealButton href="/signup">Start a vault — free</SealButton>
              <Link
                href="/signin"
                className="text-env-cream-mid decoration-env-indigo-line hover:text-env-cream text-sm underline underline-offset-[6px] transition-colors"
              >
                Sign in
              </Link>
            </div>
          </div>
        </div>
      </section>
    </main>
  );
}
