import Link from "next/link";
import { Logo } from "@/components/logo";

const columns = [
  {
    heading: "Product",
    links: [
      { href: "/features", label: "Features" },
      { href: "/security", label: "Security" },
      { href: "/pricing", label: "Pricing" },
    ],
  },
  {
    heading: "Company",
    links: [
      { href: "/contact", label: "Contact" },
      { href: "/privacy", label: "Privacy" },
      { href: "/terms", label: "Terms" },
    ],
  },
];

export function MarketingFooter() {
  const year = new Date().getFullYear();

  return (
    <footer className="env-surface border-t border-[var(--env-line)] bg-[var(--env-ink)]">
      <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 lg:px-8">
        <div className="grid gap-12 sm:grid-cols-2 lg:grid-cols-12">
          <div className="lg:col-span-5">
            <div className="flex items-center gap-3">
              <Logo size={26} showText={false} />
              <span className="text-[15px] font-semibold text-[var(--env-cream)]">Vaultly</span>
            </div>
            <p className="mt-4 max-w-[36ch] text-sm leading-relaxed text-[rgba(244,245,242,0.6)]">
              Sealed credential sharing for engineering teams. Every secret encrypted, every access
              logged, every grant revocable.
            </p>
            <div className="env-num mt-6 inline-flex items-center gap-3 rounded-sm border border-[var(--env-line-soft)] px-3 py-2 text-[10px] tracking-[0.18em] text-[rgba(244,245,242,0.5)] uppercase">
              <span aria-hidden>✉</span>
              hello@vaultly.dev
            </div>
          </div>

          {columns.map((col) => (
            <nav key={col.heading} className="lg:col-span-2" aria-label={col.heading}>
              <h3 className="env-num text-[10px] tracking-[0.22em] text-[rgba(244,245,242,0.58)] uppercase">
                {col.heading}
              </h3>
              <ul className="mt-5 space-y-3">
                {col.links.map((link) => (
                  <li key={link.href}>
                    <Link
                      href={link.href}
                      className="text-sm text-[rgba(244,245,242,0.7)] underline decoration-transparent underline-offset-[5px] transition-colors hover:text-[var(--env-cream)] hover:decoration-[rgba(74,108,195,0.6)]"
                    >
                      {link.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </nav>
          ))}

          <div className="lg:col-span-3">
            <h3 className="env-num text-[10px] tracking-[0.22em] text-[rgba(244,245,242,0.58)] uppercase">
              Spec
            </h3>
            <dl className="env-num mt-5 space-y-2.5 text-[11.5px] text-[rgba(244,245,242,0.6)]">
              <div className="flex justify-between gap-4 border-b border-[var(--env-line-soft)] pb-2">
                <dt>Cipher</dt>
                <dd className="text-[rgba(244,245,242,0.85)]">AES-256-GCM</dd>
              </div>
              <div className="flex justify-between gap-4 border-b border-[var(--env-line-soft)] pb-2">
                <dt>Audit</dt>
                <dd className="text-[rgba(244,245,242,0.85)]">append-only</dd>
              </div>
              <div className="flex justify-between gap-4">
                <dt>Isolation</dt>
                <dd className="text-[rgba(244,245,242,0.85)]">workspace</dd>
              </div>
            </dl>
          </div>
        </div>

        <div className="mt-14 flex flex-col items-start justify-between gap-4 border-t border-[var(--env-line-soft)] pt-6 sm:flex-row sm:items-center">
          <p className="env-num text-[11px] text-[rgba(244,245,242,0.58)]">
            © {year} Vaultly · all rights reserved
          </p>
          <p className="env-num text-[10px] tracking-[0.18em] text-[rgba(244,245,242,0.55)] uppercase">
            every open leaves a record
          </p>
        </div>
      </div>
    </footer>
  );
}
