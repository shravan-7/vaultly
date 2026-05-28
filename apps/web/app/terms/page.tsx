import { MarketingHeader, MarketingFooter } from "@/components/marketing";

export default function TermsPage() {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      <MarketingHeader />

      <main className="flex-1">
        <div className="mx-auto max-w-3xl px-4 py-24 sm:px-6 lg:px-8">
          <h1 className="mb-8 text-3xl font-semibold tracking-tight sm:text-4xl">
            Terms of Service
          </h1>

          <div className="prose prose-invert max-w-none">
            <p className="text-muted-foreground mb-8">Last updated: May 2026</p>

            <section className="mb-8">
              <h2 className="mb-4 text-xl font-semibold">
                Acceptance of Terms
              </h2>
              <p className="text-muted-foreground leading-relaxed">
                By accessing or using Vaultly, you agree to be bound by these
                Terms of Service. If you do not agree to these terms, please do
                not use our service.
              </p>
            </section>

            <section className="mb-8">
              <h2 className="mb-4 text-xl font-semibold">
                Account Responsibilities
              </h2>
              <p className="text-muted-foreground leading-relaxed">
                You are responsible for maintaining the confidentiality of your
                account credentials and for all activities that occur under your
                account. You agree to notify us immediately of any unauthorized
                use of your account.
              </p>
            </section>

            <section className="mb-8">
              <h2 className="mb-4 text-xl font-semibold">Acceptable Use</h2>
              <p className="text-muted-foreground leading-relaxed">
                You agree not to use Vaultly to store illegal content, violate
                the security of any computer network, or attempt to gain
                unauthorized access to any service or data. We reserve the right
                to terminate accounts that violate these terms.
              </p>
            </section>

            <section className="mb-8">
              <h2 className="mb-4 text-xl font-semibold">
                Service Availability
              </h2>
              <p className="text-muted-foreground leading-relaxed">
                Vaultly is provided &quot;as is&quot; without warranties of any
                kind. We do not guarantee uninterrupted service or that the
                service will be free of errors.
              </p>
            </section>

            <section>
              <h2 className="mb-4 text-xl font-semibold">Changes to Terms</h2>
              <p className="text-muted-foreground leading-relaxed">
                We reserve the right to modify these terms at any time.
                Continued use of the service after changes constitutes
                acceptance of the new terms.
              </p>
            </section>
          </div>
        </div>
      </main>

      <MarketingFooter />
    </div>
  );
}
