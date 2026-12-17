import Link from "next/link";
import { Logo } from "@/components/logo";
import { LICENSE_SPDX, LICENSE_URL } from "@/lib/site";

const columns = [
  {
    heading: "Product",
    links: [
      { href: "/features", label: "Features" },
      { href: "/security", label: "Security" },
    ],
  },
];

/**
 * MarketingFooter - links to the source of this instance and its license
 * (AGPL §13, ADR-056). sourceUrl is read on the server at request time.
 */
export function MarketingFooter({ sourceUrl }: { sourceUrl: string }) {
  const year = new Date().getFullYear();

  return (
    <footer className="border-border-subtle bg-background border-t">
      <div className="mx-auto max-w-6xl px-4 py-14 sm:px-6">
        <div className="grid gap-10 sm:grid-cols-2 lg:grid-cols-12">
          <div className="lg:col-span-5">
            <div className="flex items-center gap-2.5">
              <Logo size={24} showText={false} />
              <span className="text-foreground text-[14.5px] font-semibold">Vaultly</span>
            </div>
            <p className="text-muted-foreground mt-4 max-w-[36ch] text-[13.5px] leading-relaxed">
              Your team&apos;s secrets, kept quietly. Every value encrypted, every open recorded,
              every grant revocable.
            </p>
          </div>

          {columns.map((col) => (
            <nav key={col.heading} className="lg:col-span-2" aria-label={col.heading}>
              <h3 className="microcap text-[10px]">{col.heading}</h3>
              <ul className="mt-4 space-y-2.5">
                {col.links.map((link) => (
                  <li key={link.href}>
                    <Link
                      href={link.href}
                      className="text-muted-foreground hover:text-foreground text-[13.5px] transition-colors"
                    >
                      {link.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </nav>
          ))}

          <nav className="lg:col-span-2" aria-label="Open source">
            <h3 className="microcap text-[10px]">Open source</h3>
            <ul className="mt-4 space-y-2.5">
              {[
                { href: sourceUrl, label: "Source code" },
                { href: LICENSE_URL, label: "License" },
              ].map((link) => (
                <li key={link.label}>
                  <a
                    href={link.href}
                    className="text-muted-foreground hover:text-foreground text-[13.5px] transition-colors"
                  >
                    {link.label}
                  </a>
                </li>
              ))}
            </ul>
          </nav>

          <div className="lg:col-span-3">
            <h3 className="microcap text-[10px]">Spec</h3>
            <dl className="mt-4 space-y-2 font-mono text-[11.5px] tabular-nums">
              <div className="border-border-subtle flex justify-between gap-4 border-b pb-2">
                <dt className="text-muted-foreground">Cipher</dt>
                <dd className="text-foreground">AES-256-GCM</dd>
              </div>
              <div className="border-border-subtle flex justify-between gap-4 border-b pb-2">
                <dt className="text-muted-foreground">Audit</dt>
                <dd className="text-foreground">append-only</dd>
              </div>
              <div className="flex justify-between gap-4">
                <dt className="text-muted-foreground">Isolation</dt>
                <dd className="text-foreground">workspace</dd>
              </div>
            </dl>
          </div>
        </div>

        <div className="border-border-subtle mt-12 flex flex-col items-start justify-between gap-3 border-t pt-6 sm:flex-row sm:items-center">
          <p className="text-faint font-mono text-[11px] tabular-nums">
            © {year} Vaultly contributors · {LICENSE_SPDX}
          </p>
          <p className="microcap text-[9px]">every open leaves a record</p>
        </div>
      </div>
    </footer>
  );
}
