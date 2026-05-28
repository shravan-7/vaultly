import { Pricing } from "@/components/pricing";
import { MarketingHeader, MarketingFooter } from "@/components/marketing";

export default function PricingPage() {
  return (
    <div className="flex min-h-screen flex-col">
      <MarketingHeader />

      {/* Pricing content */}
      <main className="flex-1">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="mb-16 text-center">
            <h1 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
              Simple, transparent pricing
            </h1>
            <p className="text-muted-foreground mx-auto max-w-2xl text-lg">
              Start free. Scale when you&apos;re ready. No credit card required
              until you upgrade.
            </p>
          </div>
          <Pricing />
        </div>
      </main>

      {/* FAQ section */}
      <section className="border-border border-t">
        <div className="mx-auto max-w-3xl px-4 py-24 sm:px-6 lg:px-8">
          <h2 className="mb-12 text-center text-2xl font-semibold tracking-tight">
            Frequently asked questions
          </h2>
          <div className="space-y-8">
            {[
              {
                q: "What happens when I exceed the Free plan limits?",
                a: "You'll be prompted to upgrade to the Pro plan. Your existing data remains accessible, but you won't be able to create new vaults or secrets until you upgrade.",
              },
              {
                q: "Can I switch between plans?",
                a: "Yes, you can upgrade or downgrade at any time. When upgrading, you'll be charged prorated for the remainder of the billing period. When downgrading, limits take effect at the end of the current period.",
              },
              {
                q: "What payment methods do you accept?",
                a: "We accept all major credit cards (Visa, Mastercard, American Express) and payments through your Stripe billing account.",
              },
              {
                q: "Is there a free trial for the Pro plan?",
                a: "Yes, we offer a 14-day free trial for the Pro plan. No credit card required to start the trial.",
              },
              {
                q: "What happens to my data if I cancel?",
                a: "Your data remains accessible in read-only mode for 30 days after cancellation. You can export your vaults at any time during this period. After 30 days, data is permanently deleted.",
              },
              {
                q: "Do you offer discounts for nonprofits or educational institutions?",
                a: "Yes, we offer special pricing for qualified nonprofits and educational institutions. Contact us for details.",
              },
            ].map((faq, i) => (
              <details key={i} className="group">
                <summary className="bg-card hover:bg-muted flex cursor-pointer items-center justify-between rounded-lg px-6 py-4 font-medium transition-colors">
                  {faq.q}
                  <svg
                    className="size-5 shrink-0 transition-transform group-open:rotate-180"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                  >
                    <path
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      strokeWidth={2}
                      d="M19 9l-7 7-7-7"
                    />
                  </svg>
                </summary>
                <p className="text-muted-foreground mt-4 px-6 leading-relaxed">
                  {faq.a}
                </p>
              </details>
            ))}
          </div>
        </div>
      </section>

      <MarketingFooter />
    </div>
  );
}
