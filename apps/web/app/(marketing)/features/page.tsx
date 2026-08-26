import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Features",
  description:
    "What Vaultly does today: sealed storage with versioning, approval-gated access, cross-org share links, and an append-only audit ledger — every feature listed as a manifest.",
};

const CATEGORIES = [
  {
    id: "storage",
    title: "Storage & lifecycle",
    intro: "A secret is a record with a life, not a string in a file.",
    features: [
      {
        name: "AES-256-GCM storage",
        line: "Every secret encrypted at the application layer before it reaches the database, one blob per version.",
      },
      {
        name: "Version history",
        line: "Every save creates a new version; prior values stay retrievable within the plan's retention window.",
      },
      {
        name: "Custom expiry",
        line: "Set an expiry date on a secret and get rotation reminders as it approaches.",
      },
      {
        name: "Trash retention",
        line: "Deleted secrets sit in a trash window before permanent purge — 7 days free, 30 on Pro.",
      },
    ],
  },
  {
    id: "access",
    title: "Access & permissions",
    intro: "Nobody reads a secret without a grant that names them.",
    features: [
      {
        name: "Request → approve",
        line: "Members request access to a vault; an admin approves, optionally scoped and time-limited.",
      },
      {
        name: "Role-based control",
        line: "Owner, admin, member, viewer — roles enforced at the service layer, not the UI.",
      },
      {
        name: "Time-limited grants",
        line: "Approvals can expire on their own; access lapses without anyone remembering to revoke it.",
      },
      {
        name: "Tenant isolation",
        line: "Workspace-scoped data separation on every query; no cross-tenant access paths exist.",
      },
    ],
  },
  {
    id: "sharing",
    title: "Sharing",
    intro: "The secure path has to be usable by people outside the product.",
    features: [
      {
        name: "Cross-org share links",
        line: "Send a secret to someone with no Vaultly account; the share page is their only surface.",
      },
      {
        name: "Optional password",
        line: "Add a password requirement on top of the link for sensitive shares.",
      },
      {
        name: "Expiring links",
        line: "Links carry a TTL and die on schedule; opening one is logged like any other access.",
      },
    ],
  },
  {
    id: "audit",
    title: "Audit",
    intro: "The ledger is the product's memory, and it cannot be edited.",
    features: [
      {
        name: "Append-only ledger",
        line: "Every interaction with a secret lands as an immutable row: grants, retrievals, expiries, revocations.",
      },
      {
        name: "Addressed records",
        line: "Each entry names the actor, the action, the target, and the time — answerable, not anonymized.",
      },
      {
        name: "Plan-scoped window",
        line: "30 days of history on Free, unlimited on Pro; rows are never physically rewritten either way.",
      },
    ],
  },
  {
    id: "platform",
    title: "Platform",
    intro: "The interfaces that exist today, and their boundaries.",
    features: [
      {
        name: "REST API",
        line: "A hand-written OpenAPI 3.1 spec with Swagger UI covers every endpoint.",
      },
      {
        name: "Rate limiting",
        line: "Per-plan request limits at the API edge: 60/min free, 300/min Pro.",
      },
      {
        name: "Real-time notifications",
        line: "WebSocket and email carry approval workflow and team activity.",
      },
    ],
  },
];

export default function FeaturesPage() {
  return (
    <main className="env-surface env-hatch min-h-screen font-[family-name:var(--env-grotesk)] text-[var(--env-cream)]">
      {/* Header */}
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <p className="env-postmark">feature manifest · rev 2026-08</p>
          <h1 className="mt-8 max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl">
            Everything the vault does, itemized.
          </h1>
          <p className="mt-6 max-w-[56ch] text-lg leading-relaxed text-[rgba(244,245,242,0.72)]">
            No roadmap items dressed as features. Every line below ships in the product today — and
            the list is organized the way a team actually uses it: store, grant, open, share, audit.
          </p>
        </div>
      </section>

      {/* Category jump strip */}
      <nav
        aria-label="Categories"
        className="sticky top-16 z-30 border-b border-[var(--env-line)] bg-[var(--env-ink)]"
      >
        <div className="mx-auto flex max-w-7xl gap-6 overflow-x-auto px-4 py-3 sm:px-6 lg:px-8">
          {CATEGORIES.map((category, i) => (
            <a
              key={category.id}
              href={`#${category.id}`}
              className="env-num shrink-0 text-[11px] tracking-[0.18em] text-[rgba(244,245,242,0.6)] uppercase transition-colors hover:text-[var(--env-cream)]"
            >
              <span className="mr-2 text-[rgba(244,245,242,0.35)]">
                {String(i + 1).padStart(2, "0")}
              </span>
              {category.title}
            </a>
          ))}
        </div>
      </nav>

      {/* Categories, as ruled manifests */}
      {CATEGORIES.map((category, i) => (
        <section
          key={category.id}
          id={category.id}
          className={`scroll-mt-32 border-b border-[var(--env-line)] ${
            i % 2 === 1 ? "bg-[var(--env-ink-2)]" : ""
          }`}
        >
          <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
            <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
              <h2 className="max-w-[16ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl lg:col-span-6">
                {category.title}
              </h2>
              <p className="max-w-[52ch] leading-relaxed text-[rgba(244,245,242,0.7)] lg:col-span-6">
                {category.intro}
              </p>
            </div>
            <ul className="mt-10 border-t border-[var(--env-line)]">
              {category.features.map((feature) => (
                <li
                  key={feature.name}
                  className="grid gap-1.5 border-b border-[var(--env-line-soft)] py-5 sm:grid-cols-[20ch_1fr] sm:gap-8"
                >
                  <span className="env-num text-[13px] font-medium tracking-[0.04em] text-[var(--env-cream)]">
                    {feature.name}
                  </span>
                  <p className="max-w-[60ch] text-[15px] leading-relaxed text-[rgba(244,245,242,0.72)]">
                    {feature.line}
                  </p>
                </li>
              ))}
            </ul>
          </div>
        </section>
      ))}

      {/* Close */}
      <section>
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <div className="env-hatch-strong rounded-sm border border-[var(--env-line)] px-6 py-12 sm:px-12">
            <div className="grid items-center gap-8 lg:grid-cols-12">
              <div className="lg:col-span-8">
                <h2 className="max-w-[20ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
                  The manifest is short. The vault is free.
                </h2>
                <p className="mt-4 max-w-[48ch] leading-relaxed text-[rgba(244,245,242,0.7)]">
                  One vault, twenty secrets, five members, and the full audit log — no card, two
                  minutes.
                </p>
              </div>
              <div className="flex flex-col gap-4 sm:flex-row lg:col-span-4 lg:justify-end">
                <Link
                  href="/security"
                  className="inline-flex h-12 items-center justify-center rounded-sm border border-[rgba(244,245,242,0.4)] px-6 text-sm font-semibold tracking-wide transition-colors hover:bg-[rgba(244,245,242,0.08)]"
                >
                  Read the security spec
                </Link>
                <Link
                  href="/signup"
                  className="env-seal inline-flex h-12 items-center justify-center px-6 text-sm font-semibold tracking-wide transition-transform hover:scale-[1.02] active:scale-[0.99]"
                >
                  Start free
                </Link>
              </div>
            </div>
          </div>
        </div>
      </section>
    </main>
  );
}
