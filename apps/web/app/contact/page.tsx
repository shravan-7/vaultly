import { Mail, MessageSquare } from "lucide-react";
import { MarketingHeader, MarketingFooter } from "@/components/marketing";

export default function ContactPage() {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      <MarketingHeader />

      <main className="flex-1">
        <div className="mx-auto max-w-3xl px-4 py-24 sm:px-6 lg:px-8">
          <h1 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
            Contact Us
          </h1>
          <p className="text-muted-foreground mb-12 text-lg">
            Questions about Vaultly? We&apos;re here to help.
          </p>

          <div className="grid gap-8 sm:grid-cols-2">
            {/* Email contact */}
            <div className="border-border bg-card rounded-xl border p-6">
              <div className="bg-accent/10 text-accent mb-4 flex size-12 items-center justify-center rounded-lg">
                <Mail className="size-6" strokeWidth={1.5} />
              </div>
              <h2 className="mb-2 text-lg font-semibold">Email us</h2>
              <p className="text-muted-foreground mb-4 text-sm">
                For general questions, support, or sales inquiries.
              </p>
              <a
                href="mailto:hello@vaultly.dev"
                className="text-accent text-sm hover:underline"
              >
                hello@vaultly.dev
              </a>
            </div>

            {/* Support */}
            <div className="border-border bg-card rounded-xl border p-6">
              <div className="bg-accent/10 text-accent mb-4 flex size-12 items-center justify-center rounded-lg">
                <MessageSquare className="size-6" strokeWidth={1.5} />
              </div>
              <h2 className="mb-2 text-lg font-semibold">Support</h2>
              <p className="text-muted-foreground mb-4 text-sm">
                Need help using Vaultly? Check our documentation or open a
                support ticket.
              </p>
              <a
                href="mailto:support@vaultly.dev"
                className="text-accent text-sm hover:underline"
              >
                support@vaultly.dev
              </a>
            </div>
          </div>

          {/* Security contact */}
          <div className="border-accent/20 bg-accent/5 mt-8 rounded-xl border p-6">
            <h2 className="mb-2 text-lg font-semibold">
              Report a security issue
            </h2>
            <p className="text-muted-foreground mb-4 text-sm">
              Found a vulnerability? Please disclose it responsibly.
            </p>
            <a
              href="mailto:security@vaultly.dev"
              className="text-accent text-sm hover:underline"
            >
              security@vaultly.dev
            </a>
          </div>

          {/* Office hours */}
          <div className="mt-12 text-center">
            <p className="text-muted-foreground text-sm">
              We typically respond within 24 hours during business days.
            </p>
          </div>
        </div>
      </main>

      <MarketingFooter />
    </div>
  );
}
