import type { Metadata } from "next";
import { AuthAwareCta } from "@/components/marketing/auth-aware-cta";
import Link from "next/link";
import { getSourceUrl } from "@/lib/site-server";
import { SECURITY_REPORT_URL } from "@/lib/site";

export const metadata: Metadata = {
  title: "Security",
  description:
    "The security properties of Vaultly, stated as a spec: AES-256-GCM at the application layer, append-only audit logging, workspace-scoped isolation.",
};

const spec: Array<[string, string]> = [
  ["Cipher", "AES-256-GCM (authenticated)"],
  ["Encryption layer", "application, before storage"],
  ["Key custody", "server environment only"],
  ["Nonce", "12 bytes, unique per operation"],
  ["Storage unit", "one encrypted blob per version"],
  ["Audit log", "append-only, never rewritten"],
  ["Tenancy", "workspace-scoped isolation"],
  ["Share links", "optional password + expiry"],
];

const boundaries = [
  {
    title: "In scope, verified",
    items: [
      "Application-layer encryption with per-operation nonces",
      "Append-only audit logging of every secret interaction",
      "Role-based access control enforced at the service layer",
      "Workspace-scoped isolation on every query",
    ],
  },
  {
    title: "Not claimed",
    items: [
      "No SOC 2, ISO 27001, or third-party audit exists today",
      "No zero-knowledge claim: keys are held server-side",
    ],
  },
  {
    title: "Not yet",
    items: ["No secret injection into CI/CD pipelines in v1", "No mobile apps; web only"],
  },
];

export default async function SecurityPage() {
  const sourceUrl = await getSourceUrl();
  return (
    <main id="main" className="text-foreground min-h-screen font-sans">
      {/* Header */}
      <section className="border-border border-b">
        <div className="mx-auto max-w-6xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <h1 className="max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl lg:text-[3.6rem]">
            The security posture, as a spec.
          </h1>
          <p className="text-faint mt-5 font-mono text-[12px] tracking-[0.1em] uppercase tabular-nums">
            security specification · rev 2026-08
          </p>
          <p className="text-muted-foreground mt-6 max-w-[52ch] text-lg leading-relaxed">
            Pre-launch trust is earned with what actually exists. This page states the properties
            the running system has today, and marks the ones it does not claim. Every line is backed
            by a written record — the security spec, the architecture, and the decision log that
            produced it.
          </p>
        </div>
      </section>

      {/* The spec sheet */}
      <section className="border-border border-b">
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-10 lg:grid-cols-12">
            <div className="lg:col-span-4">
              <h2 className="text-2xl font-semibold tracking-[-0.02em]">System properties</h2>
              <p className="text-muted-foreground mt-4 max-w-[40ch] text-[15px] leading-relaxed">
                Every value below describes the implemented system, not a roadmap.
              </p>
              <p className="microcap mt-8">docs/SECURITY.md · rev 2026-12</p>
            </div>
            <div className="lg:col-span-8">
              <dl className="border-border grid grid-cols-1 border-t sm:grid-cols-2">
                {spec.map(([term, value]) => (
                  <div
                    key={term}
                    className="border-border-subtle flex items-baseline justify-between gap-6 border-b py-3.5 pr-2"
                  >
                    <dt className="microcap tracking-[0.14em] normal-case">{term}</dt>
                    <dd className="text-foreground text-right font-mono text-[12.5px] tabular-nums">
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
      <section className="border-border bg-panel border-b">
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid items-center gap-14 lg:grid-cols-2">
            <div>
              <h2 className="max-w-[16ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
                Sealed before it is stored.
              </h2>
              <p className="text-muted-foreground mt-5 max-w-[44ch] leading-relaxed">
                Encryption happens at the application layer, before data reaches the database, and
                decryption happens only on an authorized retrieval inside the server environment.
                The auth tag on every blob certifies that the stored bytes were not altered.
              </p>
              <div className="mt-8 inline-flex items-center gap-3">
                <span className="border-sage-line text-foreground rounded-lg border px-2.5 py-1 font-mono text-[11px] tracking-[0.18em] uppercase tabular-nums">
                  encrypted before storage
                </span>
                <span className="text-faint font-mono text-[12px] tabular-nums">
                  on every stored version
                </span>
              </div>
            </div>

            <div className="bg-card border-border-subtle rounded-lg border px-5 py-5">
              <div className="space-y-3 font-mono text-[12.5px] leading-relaxed tabular-nums">
                <div className="flex items-baseline gap-3">
                  <span className="text-faint w-4">1</span>
                  <span className="text-foreground">plaintext arrives over TLS</span>
                </div>
                <div className="flex items-baseline gap-3">
                  <span className="text-faint w-4">2</span>
                  <span className="text-foreground">
                    nonce = random(12){" "}
                    <span className="text-muted-foreground">{"// unique, per operation"}</span>
                  </span>
                </div>
                <div className="flex items-baseline gap-3">
                  <span className="text-faint w-4">3</span>
                  <span className="text-foreground">
                    ciphertext = AES-256-GCM(key, nonce, plaintext)
                  </span>
                </div>
                <div className="flex items-baseline gap-3">
                  <span className="text-faint w-4">4</span>
                  <span className="text-foreground">
                    store base64(nonce ‖ ciphertext), one blob per version
                  </span>
                </div>
                <div className="text-muted-foreground border-border-subtle mt-4 border-t pt-3 text-[12px]">
                  key lives in the server environment · GCM auth tag certifies integrity · every
                  retrieval is logged before decryption returns
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Verified vs not claimed — the honest ledger */}
      <section className="border-border border-b">
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid gap-8 lg:grid-cols-12 lg:items-end">
            <h2 className="max-w-[18ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl lg:col-span-6">
              What is verified, and what is not claimed.
            </h2>
            <p className="text-muted-foreground max-w-[52ch] leading-relaxed lg:col-span-6">
              The first list is enforceable in the running system. The second is the set of things
              Vaultly does not have — listed so nobody has to guess.
            </p>
          </div>
          <div className="mt-12 grid gap-6 lg:grid-cols-2">
            {boundaries.map((col) => (
              <div key={col.title}>
                <h3 className="microcap">{col.title}</h3>
                <ul className="border-border mt-5 border-t">
                  {col.items.map((item) => (
                    <li
                      key={item}
                      className="border-border-subtle flex items-baseline gap-3 border-b py-3.5"
                    >
                      <span
                        className={`shrink-0 font-medium ${
                          col.title === "Not claimed" ? "text-muted-foreground" : "text-sage"
                        }`}
                      >
                        {col.title === "Not claimed" ? "not claimed" : "verified"}
                      </span>
                      <span className="text-foreground text-[15px] leading-relaxed">{item}</span>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
          <p className="text-faint mt-8 text-[12.5px]">
            Records:{" "}
            <a
              href={`${sourceUrl}/blob/main/docs/SECURITY.md`}
              className="decoration-sage-line text-foreground underline underline-offset-[4px]"
            >
              docs/SECURITY.md
            </a>{" "}
            ·{" "}
            <a
              href={`${sourceUrl}/blob/main/docs/ARCHITECTURE.md`}
              className="decoration-sage-line text-foreground underline underline-offset-[4px]"
            >
              docs/ARCHITECTURE.md
            </a>{" "}
            ·{" "}
            <a
              href={`${sourceUrl}/tree/main/docs/adr`}
              className="decoration-sage-line text-foreground underline underline-offset-[4px]"
            >
              the decision log
            </a>{" "}
            — published in the source repository
          </p>
        </div>
      </section>

      {/* Report a vulnerability */}
      <section className="border-border bg-panel border-b">
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="grid items-center gap-8 lg:grid-cols-12">
            <div className="lg:col-span-8">
              <h2 className="text-2xl font-semibold tracking-[-0.02em]">Found a vulnerability?</h2>
              <p className="text-muted-foreground mt-4 max-w-[52ch] leading-relaxed">
                Report a vulnerability in Vaultly privately, on GitHub, as its security policy
                describes; please don&apos;t open a public issue. A problem with this particular
                instance, such as its configuration, goes to whoever runs it.
              </p>
            </div>
            <div className="lg:col-span-4 lg:text-right">
              <a
                href={SECURITY_REPORT_URL}
                className="border-border hover:bg-muted inline-flex h-12 items-center justify-center rounded-lg border px-6 font-mono text-sm font-semibold tracking-wide tabular-nums transition-colors"
              >
                Report a vulnerability
              </a>
            </div>
          </div>
        </div>
      </section>

      {/* Close */}
      <section>
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="border-border rounded-lg border px-6 py-12 sm:px-12">
            <div className="grid items-center gap-8 lg:grid-cols-[1fr_auto]">
              <div>
                <h2 className="max-w-[20ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
                  Read the records, then run the vault.
                </h2>
                <p className="text-muted-foreground mt-4 max-w-[48ch] leading-relaxed">
                  The design records are in the repository; the vault is free to start and takes two
                  minutes.
                </p>
              </div>
              <div className="flex flex-col gap-4 sm:flex-row lg:justify-end">
                <Link
                  href="/features"
                  className="border-border hover:bg-muted inline-flex h-14 items-center justify-center rounded-lg border px-6 text-[15px] font-medium whitespace-nowrap transition-colors"
                >
                  See the features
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
