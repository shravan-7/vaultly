"use client";

import { useState } from "react";
import { Mail, MessageSquare, Shield, Send, Check } from "lucide-react";
import { MarketingHeader } from "@/components/marketing/header";

export default function ContactPage() {
  const [isSubmitted, setIsSubmitted] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);

  const handleSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setIsSubmitting(true);

    // Simulate form submission
    await new Promise((resolve) => setTimeout(resolve, 1000));

    setIsSubmitting(false);
    setIsSubmitted(true);
  };

  if (isSubmitted) {
    return (
      <>
        <MarketingHeader />
        <main className="flex-1">
          <div className="mx-auto max-w-2xl px-4 py-24 text-center sm:px-6 lg:px-8">
            <div className="bg-success/10 text-success mx-auto mb-6 flex size-16 items-center justify-center rounded-full">
              <Check className="size-8" strokeWidth={2.5} />
            </div>
            <h1 className="mb-4 text-3xl font-semibold tracking-tight">
              Message sent
            </h1>
            <p className="text-muted-foreground text-lg">
              Thanks for reaching out. We will get back to you within 24 hours
              during business days.
            </p>
            <button
              onClick={() => setIsSubmitted(false)}
              className="border-border bg-card hover:bg-muted mt-8 inline-flex items-center gap-2 rounded-lg border px-6 py-3 text-sm font-medium transition-colors"
            >
              Send another message
            </button>
          </div>
        </main>
      </>
    );
  }

  return (
    <>
      <MarketingHeader />

      <main className="flex-1">
        <div className="mx-auto max-w-3xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="mb-12">
            <h1 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
              Contact Us
            </h1>
            <p className="text-muted-foreground text-lg">
              Questions about Vaultly? We are here to help.
            </p>
          </div>

          <div className="grid gap-12 lg:grid-cols-3">
            {/* Contact form */}
            <div className="lg:col-span-2">
              <form onSubmit={handleSubmit} className="space-y-6">
                <div className="grid gap-6 sm:grid-cols-2">
                  <div className="space-y-2">
                    <label
                      htmlFor="name"
                      className="text-muted-foreground block text-sm font-medium"
                    >
                      Name
                    </label>
                    <input
                      type="text"
                      id="name"
                      name="name"
                      required
                      className="border-input bg-card text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background placeholder:text-muted-foreground/60 w-full rounded-lg border px-4 py-2.5 text-sm transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
                      placeholder="Your name"
                    />
                  </div>
                  <div className="space-y-2">
                    <label
                      htmlFor="email"
                      className="text-muted-foreground block text-sm font-medium"
                    >
                      Email
                    </label>
                    <input
                      type="email"
                      id="email"
                      name="email"
                      required
                      className="border-input bg-card text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background placeholder:text-muted-foreground/60 w-full rounded-lg border px-4 py-2.5 text-sm transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
                      placeholder="you@example.com"
                    />
                  </div>
                </div>

                <div className="space-y-2">
                  <label
                    htmlFor="subject"
                    className="text-muted-foreground block text-sm font-medium"
                  >
                    Subject
                  </label>
                  <select
                    id="subject"
                    name="subject"
                    required
                    className="border-input bg-card text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background placeholder:text-muted-foreground/60 w-full rounded-lg border px-4 py-2.5 text-sm transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
                  >
                    <option value="">Select a topic</option>
                    <option value="general">General inquiry</option>
                    <option value="support">Technical support</option>
                    <option value="sales">Sales question</option>
                    <option value="feedback">Product feedback</option>
                    <option value="other">Other</option>
                  </select>
                </div>

                <div className="space-y-2">
                  <label
                    htmlFor="message"
                    className="text-muted-foreground block text-sm font-medium"
                  >
                    Message
                  </label>
                  <textarea
                    id="message"
                    name="message"
                    required
                    rows={5}
                    className="border-input bg-card text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background placeholder:text-muted-foreground/60 w-full resize-none rounded-lg border px-4 py-2.5 text-sm transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
                    placeholder="How can we help you?"
                  />
                </div>

                <button
                  type="submit"
                  disabled={isSubmitting}
                  className="group bg-accent text-accent-foreground hover:bg-accent-hover active:bg-accent-active focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-12 items-center justify-center gap-2 rounded-lg px-8 text-base font-medium transition-all hover:-translate-y-px hover:shadow-lg focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0 disabled:pointer-events-none disabled:opacity-50"
                >
                  {isSubmitting ? (
                    <>
                      <svg
                        className="size-4 animate-spin"
                        fill="none"
                        viewBox="0 0 24 24"
                      >
                        <circle
                          className="opacity-25"
                          cx="12"
                          cy="12"
                          r="10"
                          stroke="currentColor"
                          strokeWidth="4"
                        />
                        <path
                          className="opacity-75"
                          fill="currentColor"
                          d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
                        />
                      </svg>
                      Sending...
                    </>
                  ) : (
                    <>
                      Send message
                      <Send className="size-4" />
                    </>
                  )}
                </button>
              </form>

              <p className="text-muted-foreground mt-6 text-center text-sm">
                We typically respond within 24 hours during business days.
              </p>
            </div>

            {/* Quick contact options */}
            <div className="space-y-4">
              <div className="border-border bg-card rounded-xl border p-5">
                <div className="bg-accent/10 text-accent mb-3 flex size-10 items-center justify-center rounded-lg">
                  <Mail className="size-5" strokeWidth={1.5} />
                </div>
                <h3 className="mb-1 text-sm font-semibold">General</h3>
                <a
                  href="mailto:hello@vaultly.dev"
                  className="text-accent text-sm hover:underline"
                >
                  hello@vaultly.dev
                </a>
              </div>

              <div className="border-border bg-card rounded-xl border p-5">
                <div className="bg-accent/10 text-accent mb-3 flex size-10 items-center justify-center rounded-lg">
                  <MessageSquare className="size-5" strokeWidth={1.5} />
                </div>
                <h3 className="mb-1 text-sm font-semibold">Support</h3>
                <a
                  href="mailto:support@vaultly.dev"
                  className="text-accent text-sm hover:underline"
                >
                  support@vaultly.dev
                </a>
              </div>

              {/* Security contact - highlighted */}
              <div className="border-accent/20 bg-accent/5 rounded-xl border p-5">
                <div className="bg-accent/20 text-accent mb-3 flex size-10 items-center justify-center rounded-lg">
                  <Shield className="size-5" strokeWidth={1.5} />
                </div>
                <h3 className="mb-1 text-sm font-semibold">
                  Report a vulnerability
                </h3>
                <p className="text-muted-foreground mb-2 text-xs">
                  Found a security issue?
                </p>
                <a
                  href="mailto:security@vaultly.dev"
                  className="text-accent text-sm hover:underline"
                >
                  security@vaultly.dev
                </a>
              </div>
            </div>
          </div>
        </div>
      </main>
    </>
  );
}
