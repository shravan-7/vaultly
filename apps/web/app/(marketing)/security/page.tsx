import type { Metadata } from "next";
import Link from "next/link";
import { SealButton } from "@/components/marketing";
import { SECURITY_REPORT_URL } from "@/lib/site";

export const metadata: Metadata = {
  title: "Security",
  description:
    "The security properties of Vaultly, stated as a spec: AES-256-GCM at the application layer, append-only audit logging, workspace-scoped tenant isolation.",
};

const spec: Array<[string, string]> = [
  ["Cipher", "AES-256-GCM (authenticated)"],
  ["Encryption layer", "application, before storage"],
  ["Key custody", "server environment only"],
  ["Nonce", "12 bytes, unique per operation"],
  ["Storage unit", "one encrypted blob per version"],
  ["Audit log", "append-only, immutable"],
  ["Tenancy", "workspace-scoped isolation"],
  ["Share links", "optional password + TTL"],
];

const boundaries = [
  {
    title: "In scope, verified",
    items: [
      "Application-layer encryption with per-operation nonces",
      "Append-only audit logging of every secret interaction",
      "Role-based access control enforced at the service layer",
      "Workspace-scoped tenant isolation on every query",
    ],
  },
  {
    title: "Not claimed",
    items: [
      "No SOC 2, ISO 27001, or third-party audit exists today",
      "No zero-knowledge claim: keys are held server-side",
      "No secret injection into CI/CD pipelines in v1",
      "No mobile apps; web only",
    ],
  },
];

export default function SecurityPage() {
  return (
    <main id="main" className="env-surface env-hatch font-grotesk text-env-cream min-h-screen">
      {/* Header */}
      <section className="border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <p className="env-postmark">security specification · rev 2026-08</p>
          <h1 className="mt-8 max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl lg:text-[3.6rem]">
            The security posture, as a spec.
          </h1>
          <p className="text-env-cream-mid mt-6 max-w-[52ch] text-lg leading-relaxed">
            Pre-launch trust is earned with what actually exists. This page states the properties
            the running system has today, and marks the ones it does not claim. Every line is backed
            by a written record — the security spec, the architecture, and the decision log that
            produced it.
          </p>
        </div>
      </section>

      {/* The spec sheet */}
      <section className="border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-10 lg:grid-cols-12">
            <div className="lg:col-span-4">
              <h2 className="text-2xl font-semibold tracking-[-0.02em]">System properties</h2>
              <p className="text-env-cream-mid mt-4 max-w-[40ch] text-[15px] leading-relaxed">
                Every value below describes the implemented system, not a roadmap.
              </p>
              <p className="env-label mt-8">Spec VAULT-SEC-01</p>
            </div>
            <div className="lg:col-span-8">
              <dl className="border-env-line grid grid-cols-1 border-t sm:grid-cols-2">
                {spec.map(([term, value]) => (
                  <div
                    key={term}
                    className="border-env-line-soft flex items-baseline justify-between gap-6 border-b py-3.5 pr-2"
                  >
                    <dt className="env-label tracking-[0.14em] normal-case">{term}</dt>
                    <dd className="env-num text-env-cream text-right text-[12.5px]">{value}</dd>
                  </div>
                ))}
              </dl>
            </div>
          </div>
        </div>
      </section>

      {/* The pipeline, as an opened sheet */}
      <section className="border-env-line bg-env-ink-2 border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid items-center gap-14 lg:grid-cols-2">
            <div>
              <h2 className="max-w-[16ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
                Sealed before it is stored.
              </h2>
              <p className="text-env-cream-mid mt-5 max-w-[44ch] leading-relaxed">
                Encryption happens at the application layer, before data reaches the database, and
                decryption happens only on an authorized retrieval inside the server environment.
                The auth tag on every blob certifies that the stored bytes were not altered.
              </p>
              <div className="mt-8 inline-flex items-center gap-3">
                <span className="env-num border-env-indigo-line text-env-cream rounded-sm border px-2.5 py-1 text-[10px] tracking-[0.18em] uppercase">
                  stamped: encrypted at rest
                </span>
                <span className="env-num text-env-cream-dim text-[11px]">
                  on every stored version
                </span>
              </div>
            </div>

            <div className="env-cream-field env-shadow-paper-soft env-reveal rounded-sm p-1.5">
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
          </div>
        </div>
      </section>

      {/* Verified vs not claimed — the honest ledger */}
      <section className="env-hatch border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[18ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl lg:col-span-6">
              What is verified, and what is not claimed.
            </h2>
            <p className="text-env-cream-mid max-w-[52ch] leading-relaxed lg:col-span-6">
              The left column is enforceable in the running system. The right column is the set of
              things Vaultly does not have — listed so nobody has to guess.
            </p>
          </div>
          <div className="mt-12 grid gap-6 lg:grid-cols-2">
            {boundaries.map((col) => (
              <div key={col.title}>
                <h3 className="env-label">{col.title}</h3>
                <ul className="border-env-line mt-5 border-t">
                  {col.items.map((item) => (
                    <li
                      key={item}
                      className="border-env-line-soft flex items-baseline gap-3 border-b py-3.5"
                    >
                      <span
                        aria-hidden
                        className={`env-num text-[12px] ${
                          col.title === "Not claimed"
                            ? "text-env-red-ink"
                            : "text-env-indigo-bright"
                        }`}
                      >
                        {col.title === "Not claimed" ? "✕" : "●"}
                      </span>
                      <span className="text-env-cream-strong text-[15px] leading-relaxed">
                        {item}
                      </span>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
          <p className="env-label mt-8">
            Records: docs/SECURITY.md · docs/ARCHITECTURE.md · adr/ — on file in the source
            repository, not yet published
          </p>
        </div>
      </section>

      {/* Report a vulnerability */}
      <section className="border-env-line bg-env-ink-2 border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid items-center gap-8 lg:grid-cols-12">
            <div className="lg:col-span-8">
              <h2 className="text-2xl font-semibold tracking-[-0.02em]">Found a vulnerability?</h2>
              <p className="text-env-cream-mid mt-4 max-w-[52ch] leading-relaxed">
                Report a vulnerability in Vaultly privately, on GitHub, as its security policy
                describes; please don&apos;t open a public issue. A problem with this particular
                instance, such as its configuration, goes to whoever runs it.
              </p>
            </div>
            <div className="lg:col-span-4 lg:text-right">
              <a
                href={SECURITY_REPORT_URL}
                className="env-num border-env-cream-dim hover:bg-env-cream-faint inline-flex h-12 items-center justify-center rounded-sm border px-6 text-sm font-semibold tracking-wide transition-colors"
              >
                Report a vulnerability
              </a>
            </div>
          </div>
        </div>
      </section>

      {/* Close */}
      <section>
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="env-hatch-strong border-env-line rounded-sm border px-6 py-12 sm:px-12">
            <div className="grid items-center gap-8 lg:grid-cols-[1fr_auto]">
              <div>
                <h2 className="max-w-[20ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
                  Read the records, then run the vault.
                </h2>
                <p className="text-env-cream-mid mt-4 max-w-[48ch] leading-relaxed">
                  The design records are in the repository; the vault is free to start and takes two
                  minutes.
                </p>
              </div>
              <div className="flex flex-col gap-4 sm:flex-row lg:justify-end">
                <Link
                  href="/features"
                  className="border-env-cream-dim hover:bg-env-cream-faint inline-flex h-14 items-center justify-center rounded-sm border px-6 text-[15px] font-semibold tracking-wide whitespace-nowrap transition-colors"
                >
                  See the features
                </Link>
                <SealButton href="/signup">Start a vault — free</SealButton>
              </div>
            </div>
          </div>
        </div>
      </section>
    </main>
  );
}
