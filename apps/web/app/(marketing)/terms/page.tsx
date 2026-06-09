import { MarketingHeader } from "@/components/marketing/header";

const SECTIONS = [
  { id: "acceptance", title: "Acceptance of Terms" },
  { id: "account-responsibilities", title: "Account Responsibilities" },
  { id: "acceptable-use", title: "Acceptable Use" },
  { id: "service-availability", title: "Service Availability" },
  { id: "changes", title: "Changes to Terms" },
];

export default function TermsPage() {
  return (
    <>
      <MarketingHeader />

      <main className="flex-1">
        <div className="mx-auto max-w-3xl px-4 py-24 sm:px-6 lg:px-8">
          <h1 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
            Terms of Service
          </h1>
          <p className="text-muted-foreground text-lg">
            Last updated: June 15, 2026
          </p>

          {/* Table of Contents */}
          <nav className="border-border bg-muted/30 my-8 rounded-lg border p-6">
            <h2 className="text-muted-foreground mb-3 text-sm font-medium uppercase">
              On this page
            </h2>
            <ul className="space-y-2">
              {SECTIONS.map((section) => (
                <li key={section.id}>
                  <a
                    href={`#${section.id}`}
                    className="text-muted-foreground hover:text-foreground text-sm transition-colors"
                  >
                    {section.title}
                  </a>
                </li>
              ))}
            </ul>
          </nav>

          <div className="prose prose-invert prose-headings:font-semibold prose-p:leading-relaxed prose-p:text-muted-foreground prose-h2:text-xl prose-h2:mt-8 prose-h2:mb-4 max-w-3xl">
            <section id="acceptance" className="scroll-mt-24">
              <h2>Acceptance of Terms</h2>
              <p>
                By accessing or using Vaultly, you agree to be bound by these
                Terms of Service. If you do not agree to these terms, please do
                not use our service.
              </p>
            </section>

            <section id="account-responsibilities" className="scroll-mt-24">
              <h2>Account Responsibilities</h2>
              <p>
                You are responsible for maintaining the confidentiality of your
                account credentials and for all activities that occur under your
                account. You agree to notify us immediately of any unauthorized
                use of your account.
              </p>
            </section>

            <section id="acceptable-use" className="scroll-mt-24">
              <h2>Acceptable Use</h2>
              <p>
                You agree not to use Vaultly to store illegal content, violate
                the security of any computer network, or attempt to gain
                unauthorized access to any service or data. We reserve the right
                to terminate accounts that violate these terms.
              </p>
            </section>

            <section id="service-availability" className="scroll-mt-24">
              <h2>Service Availability</h2>
              <p>
                Vaultly is provided &quot;as is&quot; without warranties of any
                kind. We do not guarantee uninterrupted service or that the
                service will be free of errors.
              </p>
            </section>

            <section id="changes" className="scroll-mt-24">
              <h2>Changes to Terms</h2>
              <p>
                We reserve the right to modify these terms at any time.
                Continued use of the service after changes constitutes
                acceptance of the new terms.
              </p>
            </section>
          </div>
        </div>
      </main>
    </>
  );
}
