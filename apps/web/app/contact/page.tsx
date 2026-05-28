import { Mail, MessageSquare } from "lucide-react";
import { MarketingHeader, MarketingFooter } from "@/components/marketing";

export default function ContactPage() {
  return (
    <div className="flex min-h-screen flex-col bg-background text-foreground antialiased">
      <MarketingHeader />

      <main className="flex-1">
        <div className="mx-auto max-w-3xl px-4 py-24 sm:px-6 lg:px-8">
          <h1 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
            Contact Us
          </h1>
          <p className="text-lg text-muted-foreground mb-12">
            Questions about Vaultly? We're here to help.
          </p>

          <div className="grid gap-8 sm:grid-cols-2">
            {/* Email contact */}
            <div className="rounded-xl border border-border bg-card p-6">
              <div className="mb-4 flex size-12 items-center justify-center rounded-lg bg-accent/10 text-accent">
                <Mail className="size-6" strokeWidth={1.5} />
              </div>
              <h2 className="mb-2 text-lg font-semibold">Email us</h2>
              <p className="text-muted-foreground text-sm mb-4">
                For general questions, support, or sales inquiries.
              </p>
              <a
                href="mailto:hello@vaultly.dev"
                className="text-accent hover:underline text-sm"
              >
                hello@vaultly.dev
              </a>
            </div>

            {/* Support */}
            <div className="rounded-xl border border-border bg-card p-6">
              <div className="mb-4 flex size-12 items-center justify-center rounded-lg bg-accent/10 text-accent">
                <MessageSquare className="size-6" strokeWidth={1.5} />
              </div>
              <h2 className="mb-2 text-lg font-semibold">Support</h2>
              <p className="text-muted-foreground text-sm mb-4">
                Need help using Vaultly? Check our documentation or open a support ticket.
              </p>
              <a
                href="mailto:support@vaultly.dev"
                className="text-accent hover:underline text-sm"
              >
                support@vaultly.dev
              </a>
            </div>
          </div>

          {/* Security contact */}
          <div className="mt-8 rounded-xl border border-accent/20 bg-accent/5 p-6">
            <h2 className="mb-2 text-lg font-semibold">Report a security issue</h2>
            <p className="text-muted-foreground text-sm mb-4">
              Found a vulnerability? Please disclose it responsibly.
            </p>
            <a
              href="mailto:security@vaultly.dev"
              className="text-accent hover:underline text-sm"
            >
              security@vaultly.dev
            </a>
          </div>

          {/* Office hours */}
          <div className="mt-12 text-center">
            <p className="text-sm text-muted-foreground">
              We typically respond within 24 hours during business days.
            </p>
          </div>
        </div>
      </main>

      <MarketingFooter />
    </div>
  );
}
