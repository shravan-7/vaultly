import type { Metadata } from "next";
import Link from "next/link";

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
    <main className="env-surface env-hatch min-h-screen font-[family-name:var(--env-grotesk)] text-[var(--env-cream)]">
      {/* Header */}
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <p className="env-postmark">security specification · rev 2026-08</p>
          <h1 className="mt-8 max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl">
            The security posture, as a spec.
          </h1>
          <p className="mt-6 max-w-[56ch] text-lg leading-relaxed text-[rgba(244,245,242,0.72)]">
            Pre-launch trust is earned with what actually exists. This page states the properties
            the running system has today, and marks the ones it does not claim. The architecture and
            design records behind each line are public in the repository.
          </p>
        </div>
      </section>

      {/* The spec sheet */}
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <div className="grid gap-10 lg:grid-cols-12">
            <div className="lg:col-span-4">
              <h2 className="text-2xl font-semibold tracking-[-0.02em]">System properties</h2>
              <p className="mt-4 max-w-[40ch] text-[15px] leading-relaxed text-[rgba(244,245,242,0.7)]">
                Every value below describes the implemented system, not a roadmap.
              </p>
              <p className="env-label mt-8">Spec VAULT-SEC-01</p>
            </div>
            <div className="lg:col-span-8">
              <dl className="grid grid-cols-1 border-t border-[var(--env-line)] sm:grid-cols-2">
                {spec.map(([term, value]) => (
                  <div
                    key={term}
                    className="flex items-baseline justify-between gap-6 border-b border-[var(--env-line-soft)] py-3.5 pr-2"
                  >
                    <dt className="env-label tracking-[0.14em] normal-case">{term}</dt>
                    <dd className="env-num text-right text-[12.5px] text-[var(--env-cream)]">
                      {value}
                    </dd>
                  </div>
                ))}
              </dl>
            </div>
          </div>
        </div>
      </section>

      {/* The pipeline, as an opened sheet */}
      <section className="border-b border-[var(--env-line)] bg-[var(--env-ink-2)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <div className="grid items-center gap-14 lg:grid-cols-2">
            <div>
              <h2 className="max-w-[16ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
                Sealed before it is stored.
              </h2>
              <p className="mt-5 max-w-[44ch] leading-relaxed text-[rgba(244,245,242,0.7)]">
                Encryption happens at the application layer, before data reaches the database, and
                decryption happens only on an authorized retrieval inside the server environment.
                The auth tag on every blob certifies that the stored bytes were not altered.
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
          </div>
        </div>
      </section>

      {/* Verified vs not claimed — the honest ledger */}
      <section className="env-hatch border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[18ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl lg:col-span-6">
              What is verified, and what is not claimed.
            </h2>
            <p className="max-w-[52ch] leading-relaxed text-[rgba(244,245,242,0.7)] lg:col-span-6">
              The left column is enforceable in the running system. The right column is the set of
              things Vaultly does not have — listed so nobody has to guess.
            </p>
          </div>
          <div className="mt-12 grid gap-6 lg:grid-cols-2">
            {boundaries.map((col) => (
              <div key={col.title}>
                <h3 className="env-label">{col.title}</h3>
                <ul className="mt-5 border-t border-[var(--env-line)]">
                  {col.items.map((item) => (
                    <li
                      key={item}
                      className="flex items-baseline gap-3 border-b border-[var(--env-line-soft)] py-3.5"
                    >
                      <span
                        aria-hidden
                        className={`env-num text-[12px] ${
                          col.title === "Not claimed"
                            ? "text-[var(--env-red-ink)]"
                            : "text-[var(--env-indigo-bright)]"
                        }`}
                      >
                        {col.title === "Not claimed" ? "✕" : "●"}
                      </span>
                      <span className="text-[15px] leading-relaxed text-[rgba(244,245,242,0.8)]">
                        {item}
                      </span>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
          <p className="env-label mt-8">
            Evidence: docs/SECURITY.md · docs/ARCHITECTURE.md · adr/ in the repository
          </p>
        </div>
      </section>

      {/* Report a vulnerability */}
      <section className="border-b border-[var(--env-line)] bg-[var(--env-ink-2)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <div className="grid items-center gap-8 lg:grid-cols-12">
            <div className="lg:col-span-8">
              <h2 className="text-2xl font-semibold tracking-[-0.02em]">Found a vulnerability?</h2>
              <p className="mt-4 max-w-[52ch] leading-relaxed text-[rgba(244,245,242,0.7)]">
                We want to know before anyone else does. Report it to security@vaultly.dev with
                reproduction steps; we treat every report seriously and respond during business
                days.
              </p>
            </div>
            <div className="lg:col-span-4 lg:text-right">
              <a
                href="mailto:security@vaultly.dev"
                className="env-num inline-flex h-12 items-center justify-center rounded-sm border border-[rgba(244,245,242,0.4)] px-6 text-sm font-semibold tracking-wide transition-colors hover:bg-[rgba(244,245,242,0.08)]"
              >
                security@vaultly.dev
              </a>
            </div>
          </div>
        </div>
      </section>

      {/* Close */}
      <section>
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <div className="env-hatch-strong rounded-sm border border-[var(--env-line)] px-6 py-12 sm:px-12">
            <div className="grid items-center gap-8 lg:grid-cols-12">
              <div className="lg:col-span-8">
                <h2 className="max-w-[20ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
                  Read the records, then run the vault.
                </h2>
                <p className="mt-4 max-w-[48ch] leading-relaxed text-[rgba(244,245,242,0.7)]">
                  The design records are in the repository; the vault is free to start and takes two
                  minutes.
                </p>
              </div>
              <div className="flex flex-col gap-4 sm:flex-row lg:col-span-4 lg:justify-end">
                <Link
                  href="/features"
                  className="inline-flex h-12 items-center justify-center rounded-sm border border-[rgba(244,245,242,0.4)] px-6 text-sm font-semibold tracking-wide transition-colors hover:bg-[rgba(244,245,242,0.08)]"
                >
                  See the features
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
