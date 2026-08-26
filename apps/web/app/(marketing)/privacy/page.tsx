import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Privacy Policy",
  description: "What Vaultly collects, why, and for how long.",
};

const SECTIONS = [
  { id: "information-collected", title: "Information we collect" },
  { id: "information-use", title: "How we use it" },
  { id: "data-security", title: "Data security" },
  { id: "data-retention", title: "Data retention" },
  { id: "contact", title: "Contact" },
];

export default function PrivacyPage() {
  return (
    <main className="env-surface env-hatch min-h-screen font-[family-name:var(--env-grotesk)] text-[var(--env-cream)]">
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <p className="env-postmark">privacy policy · rev 2026-08</p>
          <h1 className="mt-8 max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl">
            What we hold, and why.
          </h1>
          <p className="env-num mt-6 text-[13px] text-[rgba(244,245,242,0.6)]">
            Last updated: June 15, 2026
          </p>
        </div>
      </section>

      <section>
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 lg:px-8">
          <div className="grid gap-12 lg:grid-cols-12">
            {/* Contents, as a routing strip */}
            <nav aria-label="On this page" className="lg:col-span-4">
              <h2 className="env-label">Contents</h2>
              <ol className="mt-5 border-t border-[var(--env-line)]">
                {SECTIONS.map((section, i) => (
                  <li key={section.id} className="border-b border-[var(--env-line-soft)]">
                    <a
                      href={`#${section.id}`}
                      className="group flex items-baseline gap-4 py-3 transition-colors hover:text-[var(--env-cream)]"
                    >
                      <span className="env-num text-[11px] text-[rgba(244,245,242,0.4)]">
                        {String(i + 1).padStart(2, "0")}
                      </span>
                      <span className="text-[14px] text-[rgba(244,245,242,0.72)] transition-colors group-hover:text-[var(--env-cream)]">
                        {section.title}
                      </span>
                    </a>
                  </li>
                ))}
              </ol>
            </nav>

            <div className="max-w-[64ch] lg:col-span-8">
              <section id="information-collected" className="scroll-mt-32">
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">
                  Information we collect
                </h2>
                <p className="mt-4 leading-relaxed text-[rgba(244,245,242,0.72)]">
                  Vaultly collects information you provide directly: your email address, name, and
                  account credentials. We also collect information about your use of the service —
                  access logs and authentication events — because that record is the product.
                </p>
              </section>

              <section id="information-use" className="mt-12 scroll-mt-32">
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">How we use it</h2>
                <p className="mt-4 leading-relaxed text-[rgba(244,245,242,0.72)]">
                  To provide, maintain, and improve the service: processing your authentication
                  requests, maintaining the audit log, and communicating with you about your
                  account. We do not sell your information.
                </p>
              </section>

              <section id="data-security" className="mt-12 scroll-mt-32">
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">Data security</h2>
                <p className="mt-4 leading-relaxed text-[rgba(244,245,242,0.72)]">
                  All secrets are encrypted with AES-256-GCM before storage, and the encryption key
                  never leaves the server environment. Every access to your vaults is recorded in an
                  append-only audit log. The full security posture is stated on the{" "}
                  <a
                    href="/security"
                    className="underline decoration-[rgba(74,108,195,0.5)] underline-offset-[4px] transition-colors hover:text-[var(--env-cream)]"
                  >
                    security page
                  </a>
                  .
                </p>
              </section>

              <section id="data-retention" className="mt-12 scroll-mt-32">
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">Data retention</h2>
                <p className="mt-4 leading-relaxed text-[rgba(244,245,242,0.72)]">
                  Audit history follows your plan tier: 30 days on Free, unlimited on Pro. Deleted
                  vaults are permanently removed after the trash window — 7 days on Free, 30 on Pro.
                  You can export your data at any time.
                </p>
              </section>

              <section id="contact" className="mt-12 scroll-mt-32">
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">Contact</h2>
                <p className="mt-4 leading-relaxed text-[rgba(244,245,242,0.72)]">
                  Questions about this policy:{" "}
                  <a
                    href="mailto:hello@vaultly.dev"
                    className="env-num text-[14px] underline decoration-[rgba(74,108,195,0.5)] underline-offset-[4px] transition-colors hover:text-[var(--env-cream)]"
                  >
                    hello@vaultly.dev
                  </a>
                </p>
              </section>
            </div>
          </div>
        </div>
      </section>
    </main>
  );
}
