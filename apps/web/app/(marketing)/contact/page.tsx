import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Contact",
  description: "Reach the Vaultly team: general, support, and security.",
};

const routes = [
  {
    label: "General",
    address: "hello@vaultly.dev",
    line: "Questions about the product, the docs, or the plan.",
  },
  {
    label: "Support",
    address: "support@vaultly.dev",
    line: "Something in the vault behaving badly.",
  },
  {
    label: "Security",
    address: "security@vaultly.dev",
    line: "Vulnerability reports. Treated seriously, answered on business days.",
  },
];

export default function ContactPage() {
  return (
    <main className="env-surface env-hatch min-h-screen font-[family-name:var(--env-grotesk)] text-[var(--env-cream)]">
      {/* Header */}
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <p className="env-postmark">correspondence · rev 2026-08</p>
          <h1 className="mt-8 max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl">
            Write to the registry.
          </h1>
          <p className="mt-6 max-w-[56ch] text-lg leading-relaxed text-[rgba(244,245,242,0.72)]">
            Three addresses, three duties. Pick the one that matches the errand and it lands with
            the person who can act on it.
          </p>
        </div>
      </section>

      {/* The three routes, as an addressed manifest */}
      <section className="border-b border-[var(--env-line)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <ul className="border-t border-[var(--env-line)]">
            {routes.map((route, i) => (
              <li
                key={route.address}
                className={`grid gap-3 border-b border-[var(--env-line-soft)] py-6 sm:grid-cols-[5ch_16ch_1fr_auto] sm:items-baseline sm:gap-8 ${
                  route.label === "Security" ? "bg-[rgba(44,74,154,0.1)]" : ""
                }`}
              >
                <span className="env-num text-[11px] tracking-[0.22em] text-[rgba(244,245,242,0.45)]">
                  {String(i + 1).padStart(2, "0")}
                </span>
                <span className="env-num text-[13px] font-medium tracking-[0.1em] text-[var(--env-cream)] uppercase">
                  {route.label}
                </span>
                <p className="max-w-[52ch] text-[15px] leading-relaxed text-[rgba(244,245,242,0.72)]">
                  {route.line}
                </p>
                <a
                  href={`mailto:${route.address}`}
                  className="env-num text-[13px] text-[var(--env-indigo-bright)] underline decoration-[rgba(74,108,195,0.5)] underline-offset-[5px] transition-colors hover:text-[var(--env-cream)]"
                >
                  {route.address}
                </a>
              </li>
            ))}
          </ul>
          <p className="env-label mt-8">
            We answer on business days · vulnerability reports are prioritized
          </p>
        </div>
      </section>

      {/* Compose, on an opened sheet */}
      <section className="border-b border-[var(--env-line)] bg-[var(--env-ink-2)]">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
          <div className="grid items-start gap-14 lg:grid-cols-2">
            <div>
              <h2 className="max-w-[16ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
                Or put it in writing here.
              </h2>
              <p className="mt-5 max-w-[44ch] leading-relaxed text-[rgba(244,245,242,0.7)]">
                The form drafts the message in your own mail client — nothing is sent through our
                servers, and nothing is stored. If you prefer, the addresses above work the same
                way.
              </p>
              <p className="env-label mt-8">Opens your mail client · no server-side copy</p>
            </div>

            <form
              action="mailto:hello@vaultly.dev"
              method="post"
              encType="text/plain"
              className="env-cream-field rounded-sm p-1.5 shadow-[0_24px_60px_-24px_rgba(0,0,0,0.7)]"
            >
              <div className="rounded-sm border border-[var(--env-cream-line)] px-5 py-5">
                <div className="grid gap-4 sm:grid-cols-2">
                  <label className="block">
                    <span className="env-num block text-[10px] tracking-[0.18em] text-[rgba(22,24,29,0.62)] uppercase">
                      Name
                    </span>
                    <input
                      type="text"
                      name="name"
                      required
                      placeholder="Your name"
                      className="env-num mt-2 w-full rounded-sm border border-[var(--env-cream-line)] bg-[var(--env-cream)] px-3 py-2.5 text-[13px] text-[var(--env-ink)] placeholder:text-[rgba(22,24,29,0.4)] focus:border-[var(--env-indigo)] focus:outline-none"
                    />
                  </label>
                  <label className="block">
                    <span className="env-num block text-[10px] tracking-[0.18em] text-[rgba(22,24,29,0.62)] uppercase">
                      Email
                    </span>
                    <input
                      type="email"
                      name="email"
                      required
                      placeholder="you@example.com"
                      className="env-num mt-2 w-full rounded-sm border border-[var(--env-cream-line)] bg-[var(--env-cream)] px-3 py-2.5 text-[13px] text-[var(--env-ink)] placeholder:text-[rgba(22,24,29,0.4)] focus:border-[var(--env-indigo)] focus:outline-none"
                    />
                  </label>
                </div>
                <label className="mt-4 block">
                  <span className="env-num block text-[10px] tracking-[0.18em] text-[rgba(22,24,29,0.62)] uppercase">
                    Message
                  </span>
                  <textarea
                    name="message"
                    required
                    rows={5}
                    placeholder="How can we help?"
                    className="env-num mt-2 w-full resize-none rounded-sm border border-[var(--env-cream-line)] bg-[var(--env-cream)] px-3 py-2.5 text-[13px] leading-relaxed text-[var(--env-ink)] placeholder:text-[rgba(22,24,29,0.4)] focus:border-[var(--env-indigo)] focus:outline-none"
                  />
                </label>
                <button
                  type="submit"
                  className="env-num mt-5 inline-flex h-11 w-full items-center justify-center rounded-sm bg-[var(--env-indigo)] px-6 text-[13px] font-semibold tracking-wide text-[var(--env-cream)] transition-colors hover:bg-[var(--env-indigo-bright)] sm:w-auto"
                >
                  Draft in your mail client
                </button>
              </div>
            </form>
          </div>
        </div>
      </section>
    </main>
  );
}
