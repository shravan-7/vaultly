import { MarketingHeader, MarketingFooter } from "@/components/marketing";

export default function PrivacyPage() {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      <MarketingHeader />

      <main className="flex-1">
        <div className="mx-auto max-w-3xl px-4 py-24 sm:px-6 lg:px-8">
          <h1 className="mb-8 text-3xl font-semibold tracking-tight sm:text-4xl">
            Privacy Policy
          </h1>

          <div className="prose prose-invert max-w-none">
            <p className="text-muted-foreground mb-8">Last updated: May 2026</p>

            <section className="mb-8">
              <h2 className="mb-4 text-xl font-semibold">
                Information We Collect
              </h2>
              <p className="text-muted-foreground leading-relaxed">
                Vaultly collects information you provide directly to us,
                including your email address, name, and account credentials. We
                also collect information about your use of our service,
                including access logs and authentication events.
              </p>
            </section>

            <section className="mb-8">
              <h2 className="mb-4 text-xl font-semibold">
                How We Use Your Information
              </h2>
              <p className="text-muted-foreground leading-relaxed">
                We use your information to provide, maintain, and improve our
                services. This includes processing your authentication requests,
                maintaining audit logs, and communicating with you about your
                account.
              </p>
            </section>

            <section className="mb-8">
              <h2 className="mb-4 text-xl font-semibold">Data Security</h2>
              <p className="text-muted-foreground leading-relaxed">
                All secrets stored in Vaultly are encrypted using AES-256-GCM
                encryption before storage. The encryption key never leaves our
                server environment. We maintain comprehensive audit logs of all
                access to your vaults.
              </p>
            </section>

            <section className="mb-8">
              <h2 className="mb-4 text-xl font-semibold">Data Retention</h2>
              <p className="text-muted-foreground leading-relaxed">
                Audit logs are retained according to your plan tier. Free plans
                retain 30 days of history, while Pro plans retain unlimited
                history. Deleted vaults are permanently removed after 30 days.
              </p>
            </section>

            <section>
              <h2 className="mb-4 text-xl font-semibold">Contact Us</h2>
              <p className="text-muted-foreground leading-relaxed">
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

      <MarketingFooter />
    </div>
  );
}
