import type { Metadata } from "next";
import Link from "next/link";
import { SealButton } from "@/components/marketing";

export const metadata: Metadata = {
  title: "Contact",
  description: "Reach the Vaultly team: general, support, and security.",
};

const routes = [
  {
    label: "General",
    address: "hello@vaultly.dev",
    line: "Questions about the product, the docs, or the plan.",
    detail: "product · pricing · partnerships",
  },
  {
    label: "Support",
    address: "support@vaultly.dev",
    line: "Something in the vault behaving badly.",
    detail: "include the workspace name and what you expected",
  },
  {
    label: "Security",
    address: "security@vaultly.dev",
    line: "Vulnerability reports. Treated seriously, answered on business days.",
    detail: "reproduction steps appreciated · no auto-reply",
  },
];

export default function ContactPage() {
  return (
    <main id="main" className="env-surface env-hatch font-grotesk text-env-cream min-h-screen">
      {/* Header */}
      <section className="border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
          <p className="env-postmark">correspondence · rev 2026-08</p>
          <h1 className="mt-8 max-w-[16ch] text-4xl leading-[1.05] font-semibold tracking-[-0.03em] text-balance sm:text-5xl lg:text-[3.6rem]">
            Write to the registry.
          </h1>
          <p className="text-env-cream-mid mt-6 max-w-[52ch] text-lg leading-relaxed">
            Three addresses, three duties. Pick the one that matches the errand and it lands with
            the person who can act on it.
          </p>
        </div>
      </section>

      {/* The three routes, as an addressed manifest */}
      <section className="border-env-line border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <ul className="border-env-line border-t">
            {routes.map((route, i) => (
              <li
                key={route.address}
                className={`border-env-line-soft grid gap-3 border-b py-6 sm:grid-cols-[5ch_16ch_1fr_24ch] sm:items-baseline sm:gap-8 ${
                  route.label === "Security" ? "bg-env-indigo-wash" : ""
                }`}
              >
                <span className="env-num text-env-cream-dim text-[11px] tracking-[0.22em]">
                  {String(i + 1).padStart(2, "0")}
                </span>
                <span className="env-num text-env-cream text-[13px] font-medium tracking-[0.1em] uppercase">
                  {route.label}
                </span>
                <p className="text-env-cream-mid max-w-[52ch] text-[15px] leading-relaxed">
                  {route.line}
                </p>
                <div className="sm:text-right">
                  <a
                    href={`mailto:${route.address}`}
                    className="env-num text-env-cream decoration-env-indigo-line hover:decoration-env-indigo text-[13px] underline underline-offset-[5px] transition-colors"
                  >
                    {route.address}
                  </a>
                  <p className="env-num text-env-cream-dim mt-1.5 text-[10.5px]">{route.detail}</p>
                </div>
              </li>
            ))}
          </ul>
          <p className="env-label mt-8">
            We answer on business days · vulnerability reports are prioritized
          </p>
        </div>
      </section>

      {/* Close */}
      <section>
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 sm:py-24 lg:px-8">
          <div className="env-hatch-strong border-env-line rounded-sm border px-6 py-12 sm:px-12">
            <div className="grid items-center gap-8 lg:grid-cols-[1fr_auto]">
              <div>
                <h2 className="max-w-[20ch] text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
                  Already using the vault?
                </h2>
                <p className="text-env-cream-mid mt-4 max-w-[48ch] leading-relaxed">
                  Support can see further into a running workspace than a cold email can. Sign in
                  first if the question involves real data.
                </p>
              </div>
              <div className="flex flex-col gap-4 sm:flex-row lg:justify-end">
                <Link
                  href="/signin"
                  className="env-num border-env-cream-dim hover:bg-env-cream-faint inline-flex h-14 items-center justify-center rounded-sm border px-6 text-[15px] font-semibold tracking-wide whitespace-nowrap transition-colors"
                >
                  Sign in
                </Link>
                <SealButton href="/signup">Start a vault — free</SealButton>
              </div>
            </div>
          </div>
        </div>
      </section>
    </main>
  );
}
