import type { Metadata } from "next";
import Link from "next/link";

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
    <div className="env-num grid grid-cols-[7ch_1fr_auto] items-baseline gap-x-4 border-b border-[var(--env-line-soft)] py-2.5 text-[13px] sm:grid-cols-[7ch_9ch_1fr_auto]">
      <span className="text-[rgba(244,245,242,0.5)]">{row.time}</span>
      <span className="hidden text-[rgba(244,245,242,0.75)] sm:block">{row.actor}</span>
      <span className="truncate">
        <span className="text-[rgba(244,245,242,0.75)] sm:hidden">{row.actor} </span>
        <span className="text-[var(--env-cream)]">{row.action}</span>
        <span> {row.target}</span>
      </span>
      {row.state === "void" ? (
        <span className="env-stamp px-2 py-0.5 text-[9px] leading-none">void</span>
      ) : (
        <span
          className={
            row.state === "opened"
              ? "text-[var(--env-indigo-bright)]"
              : "text-[rgba(244,245,242,0.58)]"
          }
        >
          {row.state === "opened" ? "◉ unsealed" : "● sealed"}
        </span>
      )}
    </div>
  );
}

function SealButton({ href, children }: { href: string; children: React.ReactNode }) {
  return (
    <Link
      href={href}
      className="env-seal group inline-flex h-14 items-center justify-center gap-3 px-9 text-[15px] font-semibold tracking-wide transition-transform hover:scale-[1.02] active:scale-[0.99]"
    >
      {children}
      <span
        aria-hidden
        className="font-mono text-xs opacity-70 transition-transform group-hover:translate-x-1"
      >
        →
      </span>
    </Link>
  );
}

export default function HomePage() {
  return (
    <main className="env-surface env-hatch min-h-screen font-[family-name:var(--env-grotesk)] text-[var(--env-cream)]">
      {/* First viewport: offer + the sealed transfer, torn open */}
      <section className="relative overflow-hidden border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 pt-16 pb-20 sm:px-6 sm:pt-24 lg:px-8">
          <div className="grid items-center gap-16 lg:grid-cols-12 lg:gap-10">
            <div className="lg:col-span-6">
              <p className="env-postmark">sealed credential registry</p>
              <h1 className="mt-8 max-w-[13ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl lg:text-[3.6rem]">
                Every secret ships sealed.
              </h1>
              <p className="mt-6 max-w-[46ch] text-lg leading-relaxed text-[rgba(244,245,242,0.72)]">
                Vaultly stores your team&apos;s credentials under tamper-evident encryption. Access
                is granted by a person, logged forever, revocable in one click. If a secret is
                opened, you see the evidence.
              </p>
              <div className="mt-10 flex flex-col gap-4 sm:flex-row sm:items-center">
                <SealButton href="/signup">Start a vault — free</SealButton>
                <Link
                  href="/security"
                  className="inline-flex h-14 items-center justify-center px-6 text-sm text-[rgba(244,245,242,0.7)] underline decoration-[rgba(74,108,195,0.5)] underline-offset-[6px] transition-colors hover:text-[var(--env-cream)]"
                >
                  Read the security spec
                </Link>
              </div>
              <p className="env-label mt-8">Free plan · no card · two minutes to first secret</p>
            </div>

            <div className="lg:col-span-6">
              <div className="relative mx-auto max-w-xl">
                <div className="env-hatch-strong relative rounded-sm border border-[var(--env-line)] p-1.5 shadow-[0_24px_60px_-24px_rgba(0,0,0,0.8)]">
                  <div className="rounded-sm border border-[var(--env-line-soft)]">
                    <div className="flex items-center justify-between gap-3 border-b border-[var(--env-line-soft)] px-5 py-3">
                      <span className="env-postmark">registry · prod-db · v41</span>
                      <span className="env-num text-[11px] text-[rgba(244,245,242,0.5)]">
                        EXP 2026-11-30 · demonstration
                      </span>
                    </div>

                    <div className="env-cream-field env-reveal relative m-5 mt-0 rounded-sm">
                      <div className="px-5 py-4">
                        <div className="flex items-baseline justify-between gap-4">
                          <span className="env-num text-sm text-[var(--env-ink)]">
                            DATABASE_URL
                          </span>
                          <span className="env-num text-xs text-[rgba(22,24,29,0.62)]">
                            opened by r.singh · grant #4108
                          </span>
                        </div>
                        <div className="env-num mt-2 truncate text-[13px] tracking-tight text-[var(--env-indigo)]">
                          postgres://vault:•••••••••@db-prod-3.internal:5432/••••
                        </div>
                        <div className="mt-3 flex items-center justify-between border-t border-[var(--env-cream-line)] pt-3">
                          <span className="env-num text-[10px] tracking-[0.18em] text-[rgba(22,24,29,0.62)] uppercase">
                            decrypted view · expires in 4h
                          </span>
                          <span className="env-num text-[10px] text-[var(--env-red-ink)]">
                            ⬤ opening logged
                          </span>
                        </div>
                      </div>
                    </div>

                    <div className="border-t border-[var(--env-line-soft)] px-5 py-3">
                      <div className="env-num flex items-center justify-between text-[10px] tracking-[0.18em] text-[rgba(244,245,242,0.5)] uppercase">
                        <span>Sealed 09:41 · Opened 09:52 · 1 view</span>
                        <span className="text-[var(--env-indigo-bright)]">evidence intact</span>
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
      <section aria-label="Product facts" className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
          <dl className="grid grid-cols-2 lg:grid-cols-4">
            {facts.map(([term, value]) => (
              <div
                key={term}
                className="border-b border-[var(--env-line-soft)] py-5 lg:border-r lg:border-b-0 lg:px-6 lg:first:pl-0 lg:last:border-r-0 lg:last:pr-0"
              >
                <dt className="env-num text-[10px] tracking-[0.2em] text-[rgba(244,245,242,0.5)] uppercase">
                  {term}
                </dt>
                <dd className="env-num mt-1.5 text-[12.5px] text-[var(--env-cream)]">{value}</dd>
              </div>
            ))}
          </dl>
        </div>
      </section>

      {/* The lifecycle, written as ledger rows — the product's loop */}
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[16ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl lg:col-span-6">
              The secure path is the fast path.
            </h2>
            <p className="max-w-[52ch] leading-relaxed text-[rgba(244,245,242,0.7)] lg:col-span-6">
              Four moves, no ceremony: store a secret, grant access, open it under supervision,
              share it outside. Every move lands in the ledger.
            </p>
          </div>
          <ol className="mt-12 border-t border-[var(--env-line)]">
            {lifecycle.map((entry) => (
              <li
                key={entry.step}
                className="border-b border-[var(--env-line-soft)] py-6 last:border-b-0"
              >
                <div className="grid gap-2 sm:grid-cols-[5ch_13ch_1fr] sm:items-baseline sm:gap-8">
                  <span className="env-num text-[11px] tracking-[0.22em] text-[rgba(244,245,242,0.45)]">
                    {entry.step}
                  </span>
                  <span className="env-num text-[13px] font-medium tracking-[0.1em] text-[var(--env-cream)] uppercase">
                    {entry.title}
                  </span>
                  <p className="max-w-[56ch] text-[15px] leading-relaxed text-[rgba(244,245,242,0.72)]">
                    {entry.line}
                  </p>
                </div>
              </li>
            ))}
          </ol>
        </div>
      </section>

      {/* The leak, as an opened channel */}
      <section className="border-b border-[var(--env-line)] bg-[var(--env-ink-2)]">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid items-center gap-14 lg:grid-cols-2">
            <div>
              <h2 className="max-w-[16ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl">
                A secret in a chat channel is an opened envelope.
              </h2>
              <p className="mt-5 max-w-[44ch] leading-relaxed text-[rgba(244,245,242,0.7)]">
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
                    <span aria-hidden className="env-num text-[var(--env-red-ink)]">
                      ✕
                    </span>
                    <span className="text-[15px] text-[rgba(244,245,242,0.8)]">{line}</span>
                  </li>
                ))}
              </ul>
            </div>

            <div className="env-cream-field relative rounded-sm p-1.5 shadow-[0_24px_60px_-24px_rgba(0,0,0,0.7)]">
              <div className="rounded-sm border border-[var(--env-cream-line)]">
                <div className="flex items-center justify-between border-b border-[var(--env-cream-line)] px-4 py-2.5">
                  <span className="env-num text-[10px] tracking-[0.18em] text-[rgba(22,24,29,0.62)] uppercase">
                    #deploy-scripts · demonstration
                  </span>
                  <span className="env-num text-[10px] text-[var(--env-red-ink)]">
                    everyone can read this
                  </span>
                </div>
                <div className="space-y-4 px-4 py-5">
                  <div className="env-num text-[13px] leading-relaxed">
                    <span className="text-[rgba(22,24,29,0.62)]">10:02 </span>
                    <span className="font-semibold">d.moreau </span>
                    <span className="text-[rgba(22,24,29,0.85)]">
                      can someone drop the prod db url here? deploying now
                    </span>
                  </div>
                  <div className="env-num rounded-sm border border-[var(--env-cream-line)] bg-[var(--env-cream-2)] p-3 text-[13px] leading-relaxed">
                    <span className="text-[rgba(22,24,29,0.62)]">10:04 </span>
                    <span className="font-semibold">j.almeida </span>
                    <span className="text-[rgba(22,24,29,0.85)]">
                      postgres://vault:hunter2@db-prod-3…
                    </span>
                    <div className="mt-2 border-t border-[var(--env-cream-line)] pt-2 text-[11px] text-[var(--env-red-ink)]">
                      forwardable · searchable · never expires · no log
                    </div>
                  </div>
                  <div className="env-num text-[13px]">
                    <span className="text-[rgba(22,24,29,0.62)]">10:05 </span>
                    <span className="font-semibold">d.moreau </span>
                    <span className="text-[rgba(22,24,29,0.85)]">ty 🙏</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Evidence: the ledger */}
      <section id="evidence" className="env-hatch border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[14ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl lg:col-span-6">
              Every open leaves a record.
            </h2>
            <p className="max-w-[52ch] leading-relaxed text-[rgba(244,245,242,0.7)] lg:col-span-6">
              The audit log is append-only: entries cannot be edited or deleted, by anyone. Grants,
              retrievals, expiries, and revocations all land here, addressed to the person who
              acted.
            </p>
          </div>
          <p className="env-label mt-6">Demonstration data, not a customer</p>
          <div className="mt-10 rounded-sm border border-[var(--env-line)] bg-[rgba(22,24,29,0.55)]">
            <div className="flex items-center justify-between border-b border-[var(--env-line-soft)] px-5 py-3">
              <span className="env-label">Audit ledger · prod-db</span>
              <span className="env-num flex items-center gap-2 text-[11px] text-[rgba(244,245,242,0.5)]">
                <span className="inline-block size-1.5 rounded-full bg-[var(--env-indigo-bright)]" />
                live
              </span>
            </div>
            <div className="px-5 py-1">
              {ledger.map((row, i) => (
                <LedgerRow key={i} row={row} />
              ))}
            </div>
            <div className="border-t border-[var(--env-line-soft)] px-5 py-3">
              <span className="env-num text-[10px] tracking-[0.18em] text-[rgba(244,245,242,0.58)] uppercase">
                append-only · immutable · newest last
              </span>
            </div>
          </div>
        </div>
      </section>

      {/* Encryption pipeline */}
      <section className="border-b border-[var(--env-line)] bg-[var(--env-ink-2)]">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid items-center gap-14 lg:grid-cols-2">
            <div className="env-cream-field rounded-sm p-1.5 shadow-[0_24px_60px_-24px_rgba(0,0,0,0.7)]">
              <div className="rounded-sm border border-[var(--env-cream-line)] px-5 py-5">
                <div className="env-num space-y-3 text-[12.5px] leading-relaxed">
                  <div className="flex items-baseline gap-3">
                    <span className="w-4 text-[rgba(22,24,29,0.4)]">1</span>
                    <span className="text-[rgba(22,24,29,0.85)]">plaintext arrives over TLS</span>
                  </div>
                  <div className="flex items-baseline gap-3">
                    <span className="w-4 text-[rgba(22,24,29,0.4)]">2</span>
                    <span className="text-[rgba(22,24,29,0.85)]">
                      nonce = random(12){" "}
                      <span className="text-[rgba(22,24,29,0.62)]">
                        {"// unique, per operation"}
                      </span>
                    </span>
                  </div>
                  <div className="flex items-baseline gap-3">
                    <span className="w-4 text-[rgba(22,24,29,0.4)]">3</span>
                    <span className="text-[rgba(22,24,29,0.85)]">
                      ciphertext = AES-256-GCM(key, nonce, plaintext)
                    </span>
                  </div>
                  <div className="flex items-baseline gap-3">
                    <span className="w-4 text-[rgba(22,24,29,0.4)]">4</span>
                    <span className="text-[rgba(22,24,29,0.85)]">
                      store base64(nonce ‖ ciphertext), one blob per version
                    </span>
                  </div>
                  <div className="mt-4 border-t border-[var(--env-cream-line)] pt-3 text-[11px] text-[rgba(22,24,29,0.6)]">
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
              <p className="mt-5 max-w-[44ch] leading-relaxed text-[rgba(244,245,242,0.7)]">
                Secrets are encrypted at the application layer before they ever reach the database,
                and decrypted only on an authorized retrieval. This is the actual pipeline, not a
                summary of it.
              </p>
              <div className="mt-8 inline-flex items-center gap-3">
                <span className="env-num rounded-sm border border-[rgba(74,108,195,0.55)] px-2.5 py-1 text-[10px] tracking-[0.18em] text-[var(--env-indigo-bright)] uppercase">
                  stamped: encrypted at rest
                </span>
                <span className="env-num text-[11px] text-[rgba(244,245,242,0.5)]">
                  on every stored version
                </span>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Plans, as stamped certificates */}
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[16ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl lg:col-span-6">
              Two certificates. One is free.
            </h2>
            <p className="max-w-[52ch] leading-relaxed text-[rgba(244,245,242,0.7)] lg:col-span-6">
              The free plan is a complete vault — one vault, twenty secrets, five members, and the
              full audit log. Pro lifts the limits when the team grows past them.
            </p>
          </div>
          <div className="mt-14 grid gap-6 lg:grid-cols-2">
            <div className="env-hatch-strong flex flex-col rounded-sm border border-[var(--env-line)] p-8">
              <div className="flex items-start justify-between gap-4">
                <div>
                  <h3 className="text-xl font-semibold">Free</h3>
                  <p className="env-num mt-1 text-[13px] text-[rgba(244,245,242,0.6)]">
                    for solo vaults and small teams
                  </p>
                </div>
                <span className="env-num rounded-sm border border-[var(--env-line)] px-2.5 py-1 text-[10px] tracking-[0.18em] text-[rgba(244,245,242,0.6)] uppercase">
                  no card
                </span>
              </div>
              <div className="env-num mt-6 flex items-baseline gap-2">
                <span className="text-4xl font-semibold tracking-tight">$0</span>
                <span className="text-sm text-[rgba(244,245,242,0.58)]">forever</span>
              </div>
              <dl className="env-num mt-6 space-y-0 border-t border-[var(--env-line-soft)] text-[12.5px]">
                {[
                  ["Vaults", "1"],
                  ["Secrets per vault", "20"],
                  ["Members", "5"],
                  ["Version retention", "30 days"],
                  ["Cross-org share links", "3 active"],
                  ["Audit history", "30 days"],
                  ["Exports", "2 / month"],
                  ["Trash window", "7 days"],
                ].map(([term, value]) => (
                  <div
                    key={term}
                    className="flex items-baseline justify-between gap-6 border-b border-[var(--env-line-soft)] py-2.5"
                  >
                    <dt className="text-[rgba(244,245,242,0.75)]">{term}</dt>
                    <dd className="text-[var(--env-cream)]">{value}</dd>
                  </div>
                ))}
              </dl>
              <div className="env-perf mt-8 h-3.5" aria-hidden />
              <Link
                href="/signup"
                className="mt-5 inline-flex h-12 items-center justify-center rounded-sm border border-[rgba(244,245,242,0.4)] px-6 text-sm font-semibold tracking-wide transition-colors hover:bg-[rgba(244,245,242,0.08)]"
              >
                Tear off a free vault
              </Link>
            </div>

            {/* Double-rule certificate frame (the inset before:-border) is
               the Pro tier marker from DESIGN.md */}
            <div className="relative flex flex-col rounded-sm border border-[var(--env-indigo)] bg-[rgba(44,74,154,0.14)] p-8 before:pointer-events-none before:absolute before:inset-[5px] before:rounded-sm before:border before:border-[rgba(74,108,195,0.45)]">
              <span className="env-num absolute top-6 right-6 rounded-sm border border-[rgba(74,108,195,0.55)] px-2.5 py-1 text-[10px] tracking-[0.18em] text-[rgba(244,245,242,0.85)] uppercase">
                unlimited
              </span>
              <h3 className="text-xl font-semibold">Pro</h3>
              <p className="env-num mt-1 text-[13px] text-[rgba(244,245,242,0.6)]">
                for orgs that run on their secrets
              </p>
              <div className="env-num mt-6 flex items-baseline gap-2">
                <span className="text-4xl font-semibold tracking-tight">Pro</span>
                <span className="text-sm text-[rgba(244,245,242,0.58)]">unlimited everything</span>
              </div>
              <dl className="env-num mt-6 space-y-0 border-t border-[var(--env-line-soft)] text-[12.5px]">
                {[
                  ["Vaults", "unlimited"],
                  ["Secrets per vault", "unlimited"],
                  ["Members", "unlimited"],
                  ["Version retention", "unlimited"],
                  ["Cross-org share links", "unlimited"],
                  ["Audit history", "unlimited"],
                  ["Exports", "unlimited"],
                  ["Trash window", "30 days"],
                  ["Admin 2FA", "mandatory"],
                ].map(([term, value]) => (
                  <div
                    key={term}
                    className="flex items-baseline justify-between gap-6 border-b border-[var(--env-line-soft)] py-2.5"
                  >
                    <dt className="text-[rgba(244,245,242,0.85)]">{term}</dt>
                    <dd className="text-[var(--env-cream)]">{value}</dd>
                  </div>
                ))}
              </dl>
              <Link
                href="/pricing"
                className="mt-8 inline-flex h-12 items-center justify-center rounded-sm bg-[var(--env-indigo)] px-6 text-sm font-semibold tracking-wide text-[var(--env-cream)] transition-colors hover:bg-[var(--env-indigo-bright)]"
              >
                Upgrade to Pro
              </Link>
            </div>
          </div>
          <p className="env-label mt-8">Billing ships with launch · upgrade UI only today</p>
        </div>
      </section>

      {/* Close */}
      <section className="relative overflow-hidden">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="env-hatch-strong relative overflow-hidden rounded-sm border border-[var(--env-line)] px-6 py-16 text-center sm:px-12">
            <h2 className="mx-auto max-w-[20ch] text-3xl font-semibold tracking-[-0.02em] text-balance sm:text-4xl">
              Seal the next secret you share.
            </h2>
            <p className="mx-auto mt-5 max-w-[44ch] leading-relaxed text-[rgba(244,245,242,0.7)]">
              Two minutes to a working vault. Free, no card, and the audit log starts recording from
              your first secret.
            </p>
            <div className="mt-10 flex flex-col items-center justify-center gap-4 sm:flex-row">
              <SealButton href="/signup">Start a vault — free</SealButton>
              <Link
                href="/signin"
                className="text-sm text-[rgba(244,245,242,0.7)] underline decoration-[rgba(74,108,195,0.5)] underline-offset-[6px] transition-colors hover:text-[var(--env-cream)]"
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
