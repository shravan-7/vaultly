import { MarketingHeader } from "@/components/marketing/header";

const SECTIONS = [
  { id: "information-collected", title: "Information We Collect" },
  { id: "information-use", title: "How We Use Your Information" },
  { id: "data-security", title: "Data Security" },
  { id: "data-retention", title: "Data Retention" },
  { id: "contact", title: "Contact Us" },
];

export default function PrivacyPage() {
  return (
    <>
      <MarketingHeader />

      <main className="flex-1">
        <div className="mx-auto max-w-3xl px-4 py-24 sm:px-6 lg:px-8">
          <h1 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
            Privacy Policy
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
            <section id="information-collected" className="scroll-mt-24">
              <h2>Information We Collect</h2>
              <p>
                Vaultly collects information you provide directly to us,
                including your email address, name, and account credentials. We
                also collect information about your use of our service,
                including access logs and authentication events.
              </p>
            </section>

            <section id="information-use" className="scroll-mt-24">
              <h2>How We Use Your Information</h2>
              <p>
                We use your information to provide, maintain, and improve our
                services. This includes processing your authentication requests,
                maintaining audit logs, and communicating with you about your
                account.
              </p>
            </section>

            <section id="data-security" className="scroll-mt-24">
              <h2>Data Security</h2>
              <p>
                All secrets stored in Vaultly are encrypted using AES-256-GCM
                encryption before storage. The encryption key never leaves our
                server environment. We maintain comprehensive audit logs of all
                access to your vaults.
              </p>
            </section>

            <section id="data-retention" className="scroll-mt-24">
              <h2>Data Retention</h2>
              <p>
                Audit logs are retained according to your plan tier. Free plans
                retain 30 days of history, while Pro plans retain unlimited
                history. Deleted vaults are permanently removed after 30 days.
              </p>
            </section>

            <section id="contact" className="scroll-mt-24">
              <h2>Contact Us</h2>
              <p>
                Questions about this privacy policy? Contact us at{" "}
                <a
                  href="mailto:hello@vaultly.dev"
                  className="text-accent hover:underline"
                >
                  hello@vaultly.dev
                </a>
              </p>
            </section>
          </div>
        </div>
      </main>
    </>
  );
}
