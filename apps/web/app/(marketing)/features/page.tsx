import type { Metadata } from "next";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { CategoryIndex } from "@/components/marketing/category-index";
import { AuthAwareCta } from "@/components/marketing/auth-aware-cta";

export const metadata: Metadata = {
  title: "Features",
  description:
    "What Vaultly does today: sealed storage with versioning, approval-gated access, cross-org share links, and an append-only audit ledger — every feature listed as a manifest.",
};

/** A flow, named as the console says it: request, then approve. */
const FLOW_LABEL = (
  <>
    Request{" "}
    <ArrowRight
      size={11}
      strokeWidth={1.75}
      aria-hidden="true"
      className="relative top-[1px] inline-block"
    />{" "}
    approve
  </>
);

const CATEGORIES = [
  {
    id: "storage",
    title: "Storage & lifecycle",
    intro: "A secret is a record with a life, not a string in a file.",
    features: [
      {
        id: "aes-256-gcm",
        name: "AES-256-GCM storage",
        line: "Every secret encrypted at the application layer before it reaches the database, one blob per version.",
      },
      {
        id: "version-history",
        name: "Version history",
        line: "Every save creates a new version; every prior value stays retrievable, and any version can be restored.",
      },
      {
        id: "custom-expiry",
        name: "Custom expiry",
        line: "Set an expiry date on a secret and get rotation reminders as it approaches.",
      },
      {
        id: "trash-retention",
        name: "Trash retention",
        line: "Deleted secrets sit in the trash, restorable, before they're purged for good.",
      },
    ],
  },
  {
    id: "access",
    title: "Access & permissions",
    intro: "Nobody reads a secret without a grant that names them.",
    features: [
      {
        id: "request-approve",
        name: FLOW_LABEL,
        line: "Members request access to a vault; an admin approves, optionally scoped and time-limited.",
      },
      {
        id: "role-based",
        name: "Role-based control",
        line: "Owner, admin, member, viewer — roles enforced at the service layer, not the UI.",
      },
      {
        id: "time-limited",
        name: "Time-limited grants",
        line: "Approvals can expire on their own; access lapses without anyone remembering to revoke it.",
      },
      {
        id: "tenant-isolation",
        name: "Tenant isolation",
        line: "Workspace-scoped data separation on every query; no cross-workspace access paths exist.",
      },
    ],
  },
  {
    id: "sharing",
    title: "Sharing",
    intro: "The secure path has to be usable by people outside the product.",
    features: [
      {
        id: "cross-org-share-links",
        name: "Cross-org share links",
        line: "Send a secret to someone with no Vaultly account; the share page is their only surface.",
      },
      {
        id: "optional-password",
        name: "Optional password",
        line: "Add a password requirement on top of the link for sensitive shares.",
      },
      {
        id: "expiring-links",
        name: "Expiring links",
        line: "Links carry an expiry and die on schedule; opening one is logged like any other access.",
      },
    ],
  },
  {
    id: "audit",
    title: "Audit",
    intro: "The ledger is the product's memory, and it cannot be edited.",
    features: [
      {
        id: "append-only-ledger",
        name: "Append-only ledger",
        line: "Every interaction with a secret lands as an immutable row: grants, retrievals, expiries, revocations.",
      },
      {
        id: "addressed-records",
        name: "Addressed records",
        line: "Each entry names the actor, the action, the target, and the time — answerable, not anonymized.",
      },
      {
        id: "kept-for-good",
        name: "Kept for good",
        line: "The whole history stays queryable and is never rewritten. Rows go only if the operator sets a retention, 30 days at least.",
      },
    ],
  },
  {
    id: "platform",
    title: "Platform",
    intro: "The interfaces that exist today.",
    features: [
      {
        id: "rest-api",
        name: "REST API",
        line: "A hand-written OpenAPI 3.1 spec covers every endpoint (docs/API_SPEC.md in the source); a Swagger UI serves it outside production.",
      },
      {
        id: "rate-limiting",
        name: "Rate limiting",
        line: "Per-user and per-IP request limits at the API edge, set by the operator.",
      },
      {
        id: "email-notifications",
        name: "Email notifications",
        line: "Email carries access requests and decisions, expiry warnings and new sign-ins.",
      },
      {
        id: "webhooks",
        name: "Chat and webhooks",
        line: "The events you choose, in Slack, Discord or Teams, or sent signed to your own URL.",
      },
    ],
  },
];

export default function FeaturesPage() {
  return (
    <main id="main" className="text-foreground min-h-screen font-sans">
      {/* Header */}
      <section className="border-border border-b">
        <div className="mx-auto max-w-6xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <h1 className="max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl lg:text-[3.6rem]">
            Everything the vault does, itemized.
          </h1>
          <p className="text-faint mt-5 font-mono text-[12px] tracking-[0.1em] uppercase tabular-nums">
            feature manifest · rev 2026-12
          </p>
          <p className="text-muted-foreground mt-6 max-w-[52ch] text-lg leading-relaxed">
            No roadmap items dressed as features. Every line below ships in the product today — open
            source (AGPL-3.0), self-hosted under your own master key, and organized the way a team
            actually uses it: store, grant, share, audit, and the platform underneath.
          </p>
        </div>
      </section>

      {/* The sticky index: grounded, tappable, and current. */}
      <CategoryIndex categories={CATEGORIES} />

      {/* Categories, as ruled manifests */}
      {CATEGORIES.map((category, i) => (
        <section
          key={category.id}
          id={category.id}
          className={`border-border scroll-mt-32 border-b ${i % 2 === 1 ? "bg-panel" : ""}`}
        >
          <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
            <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
              <h2 className="max-w-[16ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl lg:col-span-6">
                {category.title}
              </h2>
              <p className="text-muted-foreground max-w-[52ch] leading-relaxed lg:col-span-6">
                {category.intro}
              </p>
            </div>
            <ul className="border-border mt-10 border-t">
              {category.features.map((feature) => (
                <li
                  key={feature.id}
                  className="border-border-subtle grid gap-1.5 border-b py-5 sm:grid-cols-[20ch_1fr] sm:gap-8"
                >
                  <span className="text-foreground font-mono text-[13px] font-medium tracking-[0.04em] tabular-nums">
                    {feature.name}
                  </span>
                  <p className="text-muted-foreground max-w-[52ch] text-[15px] leading-relaxed">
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
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="border-border rounded-lg border px-6 py-12 sm:px-12">
            <div className="grid items-center gap-8 lg:grid-cols-[1fr_auto]">
              <div>
                <h2 className="max-w-[20ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
                  The manifest is short. The vault is yours.
                </h2>
                <p className="text-muted-foreground mt-4 max-w-[48ch] leading-relaxed">
                  Every feature above ships on the server you choose — no tiers, no quotas, no card.
                  Two minutes to the first secret.
                </p>
              </div>
              <div className="flex flex-col gap-4 sm:flex-row lg:justify-end">
                <Link
                  href="/security"
                  className="border-border hover:bg-muted inline-flex h-14 items-center justify-center rounded-lg border px-6 text-[15px] font-medium whitespace-nowrap transition-colors"
                >
                  Read the security spec
                </Link>
                <AuthAwareCta>Start a vault</AuthAwareCta>
              </div>
            </div>
          </div>
        </div>
      </section>
    </main>
  );
}
