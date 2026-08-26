import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Terms of Service",
  description: "The terms that govern use of Vaultly.",
};

const SECTIONS = [
  { id: "acceptance", title: "Acceptance of terms" },
  { id: "account-responsibilities", title: "Account responsibilities" },
  { id: "acceptable-use", title: "Acceptable use" },
  { id: "service-availability", title: "Service availability" },
  { id: "changes", title: "Changes to terms" },
];

export default function TermsPage() {
  return (
    <main className="env-surface env-hatch min-h-screen font-[family-name:var(--env-grotesk)] text-[var(--env-cream)]">
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <p className="env-postmark">terms of service · rev 2026-08</p>
          <h1 className="mt-8 max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl">
            The terms of carriage.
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
              <section id="acceptance" className="scroll-mt-32">
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">Acceptance of terms</h2>
                <p className="mt-4 leading-relaxed text-[rgba(244,245,242,0.72)]">
                  By accessing or using Vaultly, you agree to be bound by these Terms of Service. If
                  you do not agree to these terms, please do not use the service.
                </p>
              </section>

              <section id="account-responsibilities" className="mt-12 scroll-mt-32">
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">
                  Account responsibilities
                </h2>
                <p className="mt-4 leading-relaxed text-[rgba(244,245,242,0.72)]">
                  You are responsible for maintaining the confidentiality of your account
                  credentials and for all activities that occur under your account. You agree to
                  notify us immediately of any unauthorized use of your account.
                </p>
              </section>

              <section id="acceptable-use" className="mt-12 scroll-mt-32">
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">Acceptable use</h2>
                <p className="mt-4 leading-relaxed text-[rgba(244,245,242,0.72)]">
                  You agree not to use Vaultly to store illegal content, violate the security of any
                  computer network, or attempt to gain unauthorized access to any service or data.
                  We reserve the right to terminate accounts that violate these terms.
                </p>
              </section>

              <section id="service-availability" className="mt-12 scroll-mt-32">
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">Service availability</h2>
                <p className="mt-4 leading-relaxed text-[rgba(244,245,242,0.72)]">
                  Vaultly is provided &quot;as is&quot; without warranties of any kind. We do not
                  guarantee uninterrupted service or that the service will be free of errors.
                </p>
              </section>

              <section id="changes" className="mt-12 scroll-mt-32">
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">Changes to terms</h2>
                <p className="mt-4 leading-relaxed text-[rgba(244,245,242,0.72)]">
                  We reserve the right to modify these terms at any time. Continued use of the
                  service after changes constitutes acceptance of the new terms.
                </p>
              </section>
            </div>
          </div>
        </div>
      </section>
    </main>
  );
}
