import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Pricing",
  description:
    "Two plans: Free is a complete vault at $0 with no card. Pro lifts every limit. Live billing is not enabled yet — this page states what is true today.",
};

const freeLimits: Array<[string, string]> = [
  ["Vaults per org", "1"],
  ["Secrets per vault", "20"],
  ["Members", "5"],
  ["Version retention", "30 days"],
  ["Audit history", "30 days"],
  ["Cross-org share links", "3 active"],
  ["Exports", "2 / month"],
  ["Trash window", "7 days"],
  ["API rate limit", "60 req/min"],
];

const proLimits: Array<[string, string]> = [
  ["Vaults per org", "unlimited"],
  ["Secrets per vault", "unlimited"],
  ["Members", "unlimited"],
  ["Version retention", "unlimited"],
  ["Audit history", "unlimited"],
  ["Cross-org share links", "unlimited"],
  ["Exports", "unlimited"],
  ["Trash window", "30 days"],
  ["Admin 2FA", "mandatory"],
  ["API rate limit", "300 req/min"],
];

const faqs = [
  {
    q: "What happens when we hit a Free limit?",
    a: "The API returns a clear plan-limit error and the interface points you at the upgrade screen. Nothing is deleted or locked — your existing vaults and secrets stay fully readable, you just can't create past the limit until you upgrade or free space.",
  },
  {
    q: "Can I pay for Pro today?",
    a: "No. Live billing is not enabled yet: the upgrade screen exists so you can see what Pro changes, but there is no charge processing, no card collection, and no trial clock. When billing ships, this page will say so plainly.",
  },
  {
    q: "What does the free plan not include?",
    a: "Card details — that's the whole list of exclusions. Free is the complete product with plan-scoped limits: one vault, twenty secrets, five members, the full audit log, share links, and exports.",
  },
  {
    q: "What happens to our data if we stop using Vaultly?",
    a: "You can export your vaults at any time (twice a month on Free). Deleted secrets sit in the trash window — 7 days on Free, 30 on Pro — before the worker purges them permanently.",
  },
  {
    q: "Do you offer nonprofit or education pricing?",
    a: "Not yet — with live billing deferred, there is no pricing to discount. Ask us at hello@vaultly.dev when billing ships.",
  },
];

export default function PricingPage() {
  return (
    <main className="env-surface env-hatch min-h-screen font-[family-name:var(--env-grotesk)] text-[var(--env-cream)]">
      {/* Header */}
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <p className="env-postmark">rate card · rev 2026-08</p>
          <h1 className="mt-8 max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl">
            Two certificates. One is free.
          </h1>
          <p className="mt-6 max-w-[56ch] text-lg leading-relaxed text-[rgba(244,245,242,0.72)]">
            The free plan is a complete vault, not a trial — no card, no billing details, no clock.
            Pro lifts every limit when the team grows past them.
          </p>
          <p className="env-label mt-8">Live billing not enabled · upgrade UI only</p>
        </div>
      </section>

      {/* The certificates */}
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <div className="grid gap-6 lg:grid-cols-2">
            <div className="env-hatch-strong flex flex-col rounded-sm border border-[var(--env-line)] p-8">
              <div className="flex items-start justify-between gap-4">
                <div>
                  <h2 className="text-xl font-semibold">Free</h2>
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
                {freeLimits.map(([term, value]) => (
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
              <h2 className="text-xl font-semibold">Pro</h2>
              <p className="env-num mt-1 text-[13px] text-[rgba(244,245,242,0.6)]">
                for orgs that run on their secrets
              </p>
              <div className="env-num mt-6 flex items-baseline gap-2">
                <span className="text-4xl font-semibold tracking-tight">Pro</span>
                <span className="text-sm text-[rgba(244,245,242,0.58)]">unlimited everything</span>
              </div>
              <dl className="env-num mt-6 space-y-0 border-t border-[var(--env-line-soft)] text-[12.5px]">
                {proLimits.map(([term, value]) => (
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
                href="/signup"
                className="mt-8 inline-flex h-12 items-center justify-center rounded-sm bg-[var(--env-indigo)] px-6 text-sm font-semibold tracking-wide text-[var(--env-cream)] transition-colors hover:bg-[var(--env-indigo-bright)]"
              >
                Start free, upgrade later
              </Link>
              <p className="env-label mt-4">No charge processing today · no trial clock</p>
            </div>
          </div>
        </div>
      </section>

      {/* FAQ, as a ruled ledger */}
      <section className="border-b border-[var(--env-line)] bg-[var(--env-ink-2)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[16ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl lg:col-span-6">
              Questions, answered plainly.
            </h2>
            <p className="max-w-[52ch] leading-relaxed text-[rgba(244,245,242,0.7)] lg:col-span-6">
              Especially the one about why you can&apos;t give us money yet.
            </p>
          </div>
          <div className="mt-12 border-t border-[var(--env-line)]">
            {faqs.map((faq) => (
              <details key={faq.q} className="group border-b border-[var(--env-line-soft)]">
                <summary className="flex cursor-pointer list-none items-baseline justify-between gap-6 py-5 marker:hidden">
                  <span className="max-w-[52ch] text-[15px] font-medium text-[var(--env-cream)]">
                    {faq.q}
                  </span>
                  <span
                    aria-hidden
                    className="env-num shrink-0 text-[13px] text-[rgba(244,245,242,0.5)] transition-transform group-open:rotate-45"
                  >
                    +
                  </span>
                </summary>
                <p className="max-w-[64ch] pb-6 text-[15px] leading-relaxed text-[rgba(244,245,242,0.72)]">
                  {faq.a}
                </p>
              </details>
            ))}
          </div>
        </div>
      </section>

      {/* Close */}
      <section>
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <div className="env-hatch-strong rounded-sm border border-[var(--env-line)] px-6 py-12 text-center sm:px-12">
            <h2 className="mx-auto max-w-[20ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
              Start on the free certificate.
            </h2>
            <p className="mx-auto mt-4 max-w-[44ch] leading-relaxed text-[rgba(244,245,242,0.7)]">
              Two minutes to a working vault. If Pro ever matters to you, it will still be there.
            </p>
            <Link
              href="/signup"
              className="env-seal group mt-8 inline-flex h-14 items-center justify-center gap-3 px-9 text-[15px] font-semibold tracking-wide transition-transform hover:scale-[1.02] active:scale-[0.99]"
            >
              Start a vault — free
              <span
                aria-hidden
                className="font-mono text-xs opacity-70 transition-transform group-hover:translate-x-1"
              >
                →
              </span>
            </Link>
          </div>
        </div>
      </section>
    </main>
  );
}
