import type { Metadata } from "next";
import { Certificate, SealButton } from "@/components/marketing";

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
  ["Admin 2FA", "mandatory †"],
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
    <main id="main" className="env-surface env-hatch font-grotesk text-env-cream min-h-screen">
      {/* Header */}
      <section className="border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <p className="env-postmark">rate card · rev 2026-08</p>
          <h1 className="mt-8 max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl lg:text-[3.6rem]">
            Two certificates. One is free.
          </h1>
          <p className="text-env-cream-mid mt-6 max-w-[52ch] text-lg leading-relaxed">
            The free plan is a complete vault, not a trial — no card, no billing details, no clock.
            Pro lifts every limit when the team grows past them.
          </p>
          <p className="env-label mt-8">Live billing not enabled · upgrade UI only</p>
        </div>
      </section>

      {/* The certificates */}
      <section className="border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <h2 className="sr-only">Plans</h2>
          <div className="grid gap-6 lg:grid-cols-2">
            <Certificate
              tier="free"
              tagline="for solo vaults and small teams"
              price="$0"
              priceNote="forever"
              limits={freeLimits}
              cta={{ href: "/signup", label: "Tear off a free vault" }}
            />
            <Certificate
              tier="pro"
              tagline="for orgs that run on their secrets"
              price="Pro"
              priceNote="unlimited everything"
              limits={proLimits}
              cta={{ href: "/signup", label: "Start free, upgrade later" }}
              footnote="† Admin 2FA is planned for Pro — not yet live · no charge processing today · no trial clock"
            />
          </div>
        </div>
      </section>

      {/* FAQ, as a ruled ledger */}
      <section className="border-env-line bg-env-ink-2 border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[16ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl lg:col-span-6">
              Questions, answered plainly.
            </h2>
            <p className="text-env-cream-mid max-w-[52ch] leading-relaxed lg:col-span-6">
              Especially the one about why you can&apos;t give us money yet.
            </p>
          </div>
          <div className="border-env-line mt-12 border-t">
            {faqs.map((faq) => (
              <details key={faq.q} className="group border-env-line-soft border-b">
                <summary className="flex cursor-pointer list-none items-baseline justify-between gap-6 py-5 marker:hidden">
                  <span className="text-env-cream max-w-[52ch] text-[15px] font-medium">
                    {faq.q}
                  </span>
                  <span
                    aria-hidden
                    className="env-num text-env-cream-dim shrink-0 text-[13px] transition-transform group-open:rotate-45"
                  >
                    +
                  </span>
                </summary>
                <p className="text-env-cream-mid max-w-[52ch] pb-6 text-[15px] leading-relaxed">
                  {faq.a}
                </p>
              </details>
            ))}
          </div>
        </div>
      </section>

      {/* Close */}
      <section>
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="env-hatch-strong border-env-line rounded-sm border px-6 py-12 text-center sm:px-12">
            <h2 className="mx-auto max-w-[20ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
              Start on the free certificate.
            </h2>
            <p className="text-env-cream-mid mx-auto mt-4 max-w-[44ch] leading-relaxed">
              Two minutes to a working vault. If Pro ever matters to you, it will still be there.
            </p>
            <SealButton href="/signup" className="mt-8">
              Start a vault — free
            </SealButton>
          </div>
        </div>
      </section>
    </main>
  );
}
