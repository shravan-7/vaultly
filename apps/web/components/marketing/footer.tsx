import Link from "next/link";
import { Lock, Code, X, Mail } from "lucide-react";

const footerLinks = {
  product: [
    { href: "/pricing", label: "Pricing" },
    { href: "#features", label: "Features" },
    { href: "/security", label: "Security" },
  ],
  company: [
    { href: "/contact", label: "Contact" },
    { href: "/privacy", label: "Privacy" },
    { href: "/terms", label: "Terms" },
  ],
  social: [
    { href: "https://github.com/vaultly", label: "GitHub", icon: Code },
    { href: "https://twitter.com/vaultly", label: "Twitter", icon: X },
    { href: "mailto:hello@vaultly.dev", label: "Email", icon: Mail },
  ],
};

export function MarketingFooter() {
  const currentYear = new Date().getFullYear();

  return (
    <footer className="border-t border-border bg-card">
      <div className="mx-auto max-w-7xl px-4 py-16 sm:px-6 lg:px-8">
        <div className="grid gap-12 sm:grid-cols-2 lg:grid-cols-4">
          {/* Brand column */}
          <div className="space-y-4">
            <div className="flex items-center gap-2">
              <div className="flex size-8 items-center justify-center rounded-lg bg-accent text-accent-foreground">
                <Lock className="size-4" strokeWidth={1.5} />
              </div>
              <span className="font-semibold text-lg">Vaultly</span>
            </div>
            <p className="text-sm text-muted-foreground max-w-xs">
              Secure credential sharing for engineering teams.
              Encrypt, organize, and monitor access with full audit logging.
            </p>
            <div className="flex gap-4">
              {footerLinks.social.map((social) => {
                const Icon = social.icon;
                return (
                  <a
                    key={social.label}
                    href={social.href}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="flex size-9 items-center justify-center rounded-lg border border-border bg-card text-muted-foreground hover:text-foreground hover:border-border-subtle transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50"
                    aria-label={social.label}
                  >
                    <Icon className="size-4" strokeWidth={1.5} />
                  </a>
                );
              })}
            </div>
          </div>

          {/* Product links */}
          <div>
            <h3 className="mb-4 text-sm font-semibold">Product</h3>
            <ul className="space-y-3">
              {footerLinks.product.map((link) => (
                <li key={link.label}>
                  <Link
                    href={link.href}
                    className="text-sm text-muted-foreground hover:text-foreground transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 rounded-md"
                  >
                    {link.label}
                  </Link>
                </li>
              ))}
            </ul>
          </div>

          {/* Company links */}
          <div>
            <h3 className="mb-4 text-sm font-semibold">Company</h3>
            <ul className="space-y-3">
              {footerLinks.company.map((link) => (
                <li key={link.label}>
                  <Link
                    href={link.href}
                    className="text-sm text-muted-foreground hover:text-foreground transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 rounded-md"
                  >
                    {link.label}
                  </Link>
                </li>
              ))}
            </ul>
          </div>

          {/* Security badge */}
          <div>
            <h3 className="mb-4 text-sm font-semibold">Security</h3>
            <div className="space-y-3">
              <div className="flex items-start gap-3">
                <div className="flex size-5 shrink-0 items-center justify-center rounded bg-accent/10 mt-0.5">
                  <Lock className="size-3 text-accent" strokeWidth={2} />
                </div>
                <div className="text-xs text-muted-foreground">
                  <p className="font-medium text-foreground mb-1">AES-256-GCM</p>
                  <p>Encryption at rest</p>
                </div>
              </div>
              <div className="flex items-start gap-3">
                <div className="flex size-5 shrink-0 items-center justify-center rounded bg-accent/10 mt-0.5">
                  <svg className="size-3 text-accent" fill="none" viewBox="0 0 24 24" strokeWidth="2">
                    <path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" />
                  </svg>
                </div>
                <div className="text-xs text-muted-foreground">
                  <p className="font-medium text-foreground mb-1">SOC 2 Type II</p>
                  <p>Compliant</p>
                </div>
              </div>
            </div>
          </div>
        </div>

        {/* Bottom bar */}
        <div className="mt-12 border-t border-border pt-8 flex flex-col items-center justify-between gap-4 sm:flex-row">
          <p className="text-sm text-muted-foreground">
            © {currentYear} Vaultly. All rights reserved.
          </p>
          <div className="flex gap-6 text-sm text-muted-foreground">
            <Link
              href="/privacy"
              className="hover:text-foreground transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 rounded-md"
            >
              Privacy
            </Link>
            <Link
              href="/terms"
              className="hover:text-foreground transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 rounded-md"
            >
              Terms
            </Link>
          </div>
        </div>
      </div>
    </footer>
  );
}
