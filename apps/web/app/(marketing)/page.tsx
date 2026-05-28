import {
  Shield,
  Users,
  Zap,
  BarChart3,
  Eye,
  ArrowRight,
  Check,
  X,
  AlertCircle,
  ChevronRight,
  Lock,
  FileText,
  Server,
  Clock,
} from "lucide-react";
import { MarketingHeader, MarketingFooter } from "@/components/marketing";

export default function HomePage() {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      <MarketingHeader />

      {/* Hero Section - Committed emerald strategy */}
      <section className="border-border bg-accent/5 relative overflow-hidden border-b">
        {/* Abstract background elements - increased emerald presence */}
        <div className="absolute inset-0 overflow-hidden">
          <div className="bg-accent/20 absolute -top-48 -right-48 size-[600px] rounded-full blur-[128px]"></div>
          <div className="bg-accent/15 absolute -bottom-32 -left-32 size-[500px] rounded-full blur-[96px]"></div>
          <div className="bg-accent/10 absolute top-1/2 left-1/2 size-[400px] -translate-x-1/2 -translate-y-1/2 rounded-full blur-[64px]"></div>
        </div>

        <div className="relative mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8 lg:py-32">
          <div className="grid gap-12 lg:grid-cols-12 lg:gap-8">
            {/* Left: Content */}
            <div className="space-y-8 lg:col-span-7">
              {/* Badge */}
              <div className="border-accent/30 bg-accent/10 inline-flex items-center gap-2 rounded-full border px-4 py-1.5">
                <span className="relative flex size-2">
                  <span className="bg-accent absolute inline-flex h-full w-full animate-ping rounded-full opacity-75"></span>
                  <span className="bg-accent relative inline-flex size-2 rounded-full"></span>
                </span>
                <span className="text-accent text-sm font-medium">
                  Now in early access — No credit card required
                </span>
              </div>

              {/* Headline */}
              <h1 className="text-4xl leading-tight font-semibold tracking-tight sm:text-5xl lg:text-6xl">
                Secure credential sharing for{" "}
                <span className="text-accent">engineering teams</span>
              </h1>

              {/* Subheadline */}
              <p className="text-muted-foreground max-w-2xl text-lg sm:text-xl">
                Stop sharing secrets through chat, email, or unencrypted
                spreadsheets. Encrypt, organize, and monitor access with full
                audit logging.
              </p>

              {/* CTAs with defined states */}
              <div className="flex flex-col gap-4 sm:flex-row">
                <button
                  className="group bg-accent text-accent-foreground hover:bg-accent-hover active:bg-accent-active focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-12 items-center justify-center gap-2 rounded-lg px-8 text-base font-medium transition-all hover:-translate-y-px focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0 disabled:pointer-events-none disabled:opacity-50"
                  data-loading="false"
                >
                  <span className="inline-flex items-center gap-2 group-enabled:hidden">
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
                    Creating workspace...
                  </span>
                  <span className="inline-flex items-center gap-2 group-disabled:hidden">
                    Get started free
                    <ArrowRight className="size-5" />
                  </span>
                </button>
                <button
                  className="border-border bg-card text-foreground hover:bg-muted hover:border-border-subtle focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-12 items-center justify-center gap-2 rounded-lg border px-8 text-base font-medium transition-all hover:-translate-y-px focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0 disabled:pointer-events-none disabled:opacity-50"
                  disabled
                >
                  <Zap className="size-5" />
                  View demo
                  <span className="bg-muted text-muted-foreground ml-2 rounded px-1.5 py-0.5 text-xs">
                    Coming soon
                  </span>
                </button>
              </div>

              {/* Trust indicators */}
              <div className="flex flex-col gap-6 pt-4 sm:flex-row sm:pt-8">
                <div className="text-muted-foreground flex items-center gap-3">
                  <div className="bg-accent/10 flex size-8 items-center justify-center rounded-lg">
                    <Shield className="text-accent size-4" strokeWidth={1.5} />
                  </div>
                  <span className="text-sm">AES-256-GCM encryption</span>
                </div>
                <div className="text-muted-foreground flex items-center gap-3">
                  <div className="bg-accent/10 flex size-8 items-center justify-center rounded-lg">
                    <Eye className="text-accent size-4" strokeWidth={1.5} />
                  </div>
                  <span className="text-sm">Full audit logging</span>
                </div>
                <div className="text-muted-foreground flex items-center gap-3">
                  <div className="bg-accent/10 flex size-8 items-center justify-center rounded-lg">
                    <Users className="text-accent size-4" strokeWidth={1.5} />
                  </div>
                  <span className="text-sm">Role-based access control</span>
                </div>
              </div>
            </div>

            {/* Right: Visual element */}
            <div className="flex items-center lg:col-span-5">
              <div className="border-accent/20 bg-card/80 relative w-full rounded-xl border p-6 shadow-lg">
                {/* Mock terminal/code window */}
                <div className="bg-muted/50 rounded-lg p-4 font-mono text-sm">
                  <div className="border-border-subtle flex items-center gap-2 border-b pb-3">
                    <div className="flex gap-1.5">
                      <div className="bg-error/80 size-3 rounded-full"></div>
                      <div className="bg-warning/80 size-3 rounded-full"></div>
                      <div className="bg-success/80 size-3 rounded-full"></div>
                    </div>
                    <span className="text-muted-foreground text-xs">
                      vault-secret.yml
                    </span>
                  </div>
                  <pre className="pt-3 text-xs leading-relaxed">
                    <span className="text-accent">api_key:</span>{" "}
                    <span className="text-muted-foreground">
                      vaultly:encrypted:key
                    </span>
                    {"\n"}
                    <span className="text-accent">db_password:</span>{" "}
                    <span className="text-muted-foreground">••••••••••••</span>
                    {"\n"}
                    <span className="text-accent">service_token:</span>{" "}
                    <span className="text-muted-foreground">[REDACTED]</span>
                    {"\n\n"}
                    <span className="text-success"># ✓ Encrypted at rest</span>
                    {"\n"}
                    <span className="text-info"># ✓ Access logged</span>
                  </pre>
                </div>

                {/* Floating badge */}
                <div className="border-accent/20 bg-accent/10 absolute -right-3 -bottom-3 rounded-lg border px-4 py-2 backdrop-blur-sm">
                  <div className="flex items-center gap-2">
                    <Check className="text-accent size-4" strokeWidth={2.5} />
                    <span className="text-accent text-sm font-medium">
                      Vault encrypted
                    </span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Problem Section - Bento-style grid with emerald accents */}
      <section className="border-border bg-muted/30 border-b">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="mx-auto mb-16 max-w-3xl text-center">
            <div className="bg-error/10 mb-4 inline-flex items-center gap-2 rounded-full px-3 py-1">
              <X className="text-error size-4" strokeWidth={2} />
              <span className="text-error text-sm font-medium">
                Security risk
              </span>
            </div>
            <h2 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
              Your secrets are leaking
            </h2>
            <p className="text-muted-foreground text-lg">
              Every time you share a password through Slack or a spreadsheet in
              Google Drive, you&apos;re creating a security vulnerability that
              will never expire.
            </p>
          </div>

          {/* Bento-style grid - varied card sizes */}
          <div className="md:grid-auto-rows grid gap-6 md:grid-cols-[repeat(auto-fit,minmax(280px,1fr))]">
            {/* Chat apps - full width card */}
            <div className="border-error/20 from-error/5 rounded-xl border bg-gradient-to-br to-transparent p-8 md:col-span-2">
              <div className="flex gap-6">
                <div className="bg-error/10 text-error flex size-16 shrink-0 items-center justify-center rounded-xl">
                  <X className="size-8" strokeWidth={2} />
                </div>
                <div className="flex-1">
                  <h3 className="mb-3 text-xl font-medium">
                    Chat applications
                  </h3>
                  <p className="text-muted-foreground mb-4 leading-relaxed">
                    Messages in Slack, Discord, and Teams are searchable,
                    forwardable, and never expire. Once shared, you lose all
                    control.
                  </p>
                  <div className="flex flex-wrap gap-3">
                    <span className="bg-muted text-muted-foreground rounded-lg px-3 py-1 text-xs">
                      Searchable history
                    </span>
                    <span className="bg-muted text-muted-foreground rounded-lg px-3 py-1 text-xs">
                      Forwardable
                    </span>
                    <span className="bg-muted text-muted-foreground rounded-lg px-3 py-1 text-xs">
                      No expiry
                    </span>
                  </div>
                </div>
              </div>
            </div>

            {/* Spreadsheets - standard card */}
            <div className="border-border bg-card hover:border-warning/30 rounded-xl border p-6 transition-colors">
              <div className="bg-warning/10 text-warning mb-4 flex size-12 items-center justify-center rounded-lg">
                <X className="size-6" strokeWidth={2} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Shared spreadsheets</h3>
              <p className="text-muted-foreground text-sm leading-relaxed">
                Google Sheets and Excel files have access controls that can be
                accidentally widened.
              </p>
            </div>

            {/* Email - standard card */}
            <div className="border-border bg-card hover:border-error/30 rounded-xl border p-6 transition-colors">
              <div className="bg-error/10 text-error mb-4 flex size-12 items-center justify-center rounded-lg">
                <X className="size-6" strokeWidth={2} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Email and docs</h3>
              <p className="text-muted-foreground text-sm leading-relaxed">
                Email threads and Google Docs create fragmented trails that
                can&apos;t be audited or revoked.
              </p>
            </div>
          </div>
        </div>
      </section>

      {/* Security Stats Section - Replaces placeholder social proof */}
      <section className="border-border bg-accent/10 border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 lg:px-8">
          <div className="grid gap-8 sm:grid-cols-2 lg:grid-cols-4">
            {[
              { icon: Lock, label: "Encryption", value: "AES-256-GCM" },
              { icon: FileText, label: "Audit log", value: "Immutable" },
              { icon: Server, label: "Storage", value: "Encrypted at rest" },
              { icon: Shield, label: "Access", value: "Role-based" },
            ].map((stat, i) => (
              <div key={i} className="text-center">
                <div className="bg-accent/20 text-accent mb-3 inline-flex size-12 items-center justify-center rounded-xl">
                  <stat.icon className="size-6" strokeWidth={1.5} />
                </div>
                <p className="text-muted-foreground mb-1 text-sm font-medium">
                  {stat.label}
                </p>
                <p className="text-lg font-semibold">{stat.value}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Features Section - Bento-style grid with emerald emphasis */}
      <section id="features" className="border-border border-b">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="mb-16 text-center">
            <div className="bg-accent/10 mb-4 inline-flex items-center gap-2 rounded-full px-3 py-1">
              <Check className="text-accent size-4" strokeWidth={2} />
              <span className="text-accent text-sm font-medium">
                Core features
              </span>
            </div>
            <h2 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
              Built for how engineering teams actually work
            </h2>
            <p className="text-muted-foreground mx-auto max-w-2xl text-lg">
              Not a generic password manager. A credential platform designed for
              the environments where you build, deploy, and operate.
            </p>
          </div>

          {/* Bento-style grid - varied sizes with emerald highlights */}
          <div className="grid auto-rows-auto gap-6 md:grid-cols-2 lg:grid-cols-3">
            {/* Encryption - large featured card */}
            <div className="border-accent/30 from-accent/10 rounded-xl border-2 bg-gradient-to-br to-transparent p-8 lg:col-span-2">
              <div className="flex gap-6">
                <div className="bg-accent text-accent-foreground flex size-16 shrink-0 items-center justify-center rounded-xl">
                  <Lock className="size-8" strokeWidth={1.5} />
                </div>
                <div className="flex-1">
                  <div className="bg-accent/20 mb-2 inline-flex items-center gap-2 rounded-full px-3 py-1">
                    <span className="text-accent text-xs font-medium">
                      Foundation
                    </span>
                  </div>
                  <h3 className="mb-3 text-2xl font-medium">
                    End-to-end encryption
                  </h3>
                  <p className="text-muted-foreground mb-4 leading-relaxed">
                    AES-256-GCM encryption at the application layer. Secrets
                    encrypted before storage, decrypted only on authorized
                    retrieval. The encryption key never leaves the server
                    environment.
                  </p>
                  <div className="text-accent flex items-center gap-2 text-sm font-medium">
                    <span>Zero knowledge architecture</span>
                    <ChevronRight className="size-4" />
                  </div>
                </div>
              </div>
            </div>

            {/* Audit log - tall card */}
            <div className="border-border bg-card hover:border-accent/20 rounded-xl border p-6 transition-all">
              <div className="bg-accent/10 text-accent mb-4 flex size-12 items-center justify-center rounded-lg">
                <Shield className="size-6" strokeWidth={1.5} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Audit everything</h3>
              <p className="text-muted-foreground mb-4 text-sm leading-relaxed">
                Every interaction logged. View who accessed what, when, and from
                where.
              </p>
              <div className="bg-muted/50 rounded-lg p-3 font-mono text-xs">
                <span className="text-muted-foreground">user@example.com</span>
                <span className="text-accent"> accessed </span>
                <span className="text-muted-foreground">prod-db</span>
                <span className="text-muted-foreground">
                  {" "}
                  at 2026-05-28T14:32:11Z
                </span>
              </div>
            </div>

            {/* Team access */}
            <div className="border-border bg-card hover:border-accent/20 rounded-xl border p-6 transition-all">
              <div className="bg-accent/10 text-accent mb-4 flex size-12 items-center justify-center rounded-lg">
                <Users className="size-6" strokeWidth={1.5} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Team access control</h3>
              <p className="text-muted-foreground mb-4 text-sm leading-relaxed">
                Grant access by vault or by secret. Members request access,
                admins approve.
              </p>
              <div className="text-accent inline-flex items-center gap-2 text-xs font-medium">
                <span>Granular permissions</span>
                <ChevronRight className="size-3" />
              </div>
            </div>

            {/* Secret expiry - wide card */}
            <div className="border-border bg-card hover:border-accent/20 rounded-xl border p-6 transition-all md:col-span-2">
              <div className="flex gap-6">
                <div className="bg-accent/10 text-accent flex size-12 shrink-0 items-center justify-center rounded-lg">
                  <Clock className="size-6" strokeWidth={1.5} />
                </div>
                <div className="flex-1">
                  <h3 className="mb-2 text-lg font-medium">Secret expiry</h3>
                  <p className="text-muted-foreground mb-4 text-sm leading-relaxed">
                    Set optional expiry dates. Get automatic reminders before
                    credentials expire. Never let a stale API key cause an
                    outage.
                  </p>
                  <div className="flex items-center gap-4 text-xs">
                    <div className="text-warning flex items-center gap-1.5">
                      <Clock className="size-3" />
                      <span>Expires in 3 days</span>
                    </div>
                    <div className="text-success flex items-center gap-1.5">
                      <Check className="size-3" />
                      <span>Active</span>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            {/* Version history */}
            <div className="border-border bg-card hover:border-accent/20 rounded-xl border p-6 transition-all">
              <div className="bg-accent/10 text-accent mb-4 flex size-12 items-center justify-center rounded-lg">
                <BarChart3 className="size-6" strokeWidth={1.5} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Version history</h3>
              <p className="text-muted-foreground mb-4 text-sm leading-relaxed">
                Every save creates a new version. Restore previous versions with
                one click.
              </p>
              <div className="text-accent inline-flex items-center gap-2 text-xs font-medium">
                <span>Unlimited history on Pro</span>
                <ChevronRight className="size-3" />
              </div>
            </div>

            {/* Secure sharing */}
            <div className="border-border bg-card hover:border-accent/20 rounded-xl border p-6 transition-all">
              <div className="bg-accent/10 text-accent mb-4 flex size-12 items-center justify-center rounded-lg">
                <Eye className="size-6" strokeWidth={1.5} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Secure sharing</h3>
              <p className="text-muted-foreground mb-4 text-sm leading-relaxed">
                Generate secure share links with optional password protection.
              </p>
              <div className="text-accent inline-flex items-center gap-2 text-xs font-medium">
                <span>Time-limited access</span>
                <ChevronRight className="size-3" />
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Security Section - Enhanced with emerald */}
      <section id="security" className="border-border bg-muted/20 border-b">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="grid gap-12 lg:grid-cols-2">
            <div>
              <div className="bg-accent/10 mb-4 inline-flex items-center gap-2 rounded-full px-3 py-1">
                <Shield className="text-accent size-4" strokeWidth={2} />
                <span className="text-accent text-sm font-medium">
                  Security first
                </span>
              </div>
              <h2 className="mb-4 text-3xl font-semibold tracking-tight">
                Security isn&apos;t a feature. It&apos;s the foundation.
              </h2>
              <p className="text-muted-foreground mb-8 text-lg">
                We encrypt secrets at the application layer using AES-256-GCM
                before they ever touch storage. The encryption key never leaves
                the server environment.
              </p>

              <div className="space-y-4">
                {[
                  "AES-256-GCM encryption at rest",
                  "Unique nonce per encryption operation",
                  "No field-level encryption — single encrypted blob per version",
                  "Append-only audit log with immutable entries",
                  "Role-based access control enforced at service layer",
                  "Workspace-scoped tenant isolation",
                ].map((item, i) => (
                  <div
                    key={i}
                    className="bg-card border-border flex items-start gap-3 rounded-lg border p-3"
                  >
                    <Check
                      className="text-accent mt-0.5 size-5 shrink-0"
                      strokeWidth={2.5}
                    />
                    <span className="text-sm leading-relaxed">{item}</span>
                  </div>
                ))}
              </div>
            </div>

            <div className="flex items-center">
              <div className="border-accent/20 bg-card w-full rounded-xl border p-6">
                <h3 className="mb-4 flex items-center gap-2 font-semibold">
                  <AlertCircle className="text-accent size-5" strokeWidth={2} />
                  <span>Encryption architecture</span>
                </h3>
                <div className="bg-accent/5 text-muted-foreground rounded-lg p-4 font-mono text-xs leading-relaxed">
                  <span className="text-accent">INPUT:</span>{" "}
                  <span className="text-foreground">
                    plaintext_secret_value
                  </span>
                  {"\n"}
                  {"\n"}
                  <span className="text-accent">1.</span> Generate unique
                  12-byte nonce
                  {"\n"}
                  <span className="text-accent">2.</span> Encrypt with
                  AES-256-GCM
                  {"\n"}
                  <span className="text-accent">3.</span> Format:{" "}
                  <span className="text-foreground">
                    base64(nonce || ciphertext)
                  </span>
                  {"\n"}
                  {"\n"}
                  <span className="text-accent">OUTPUT:</span>{" "}
                  <span className="text-foreground">
                    encrypted_blob (stored in DB)
                  </span>
                  {"\n\n"}
                  <span className="text-success">
                    ✓ Key never leaves server
                  </span>
                  {"\n"}
                  <span className="text-success">
                    ✓ Nonce unique per operation
                  </span>
                  {"\n"}
                  <span className="text-success">
                    ✓ Integrity via GCM auth tag
                  </span>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* CTA Section - Final call to action with emerald background */}
      <section className="bg-accent">
        <div className="mx-auto max-w-7xl px-4 py-20 text-center sm:px-6 lg:px-8">
          <div className="mx-auto max-w-2xl">
            <h2 className="text-accent-foreground mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
              Ready to secure your secrets?
            </h2>
            <p className="text-accent-foreground/80 mb-10 text-lg">
              Start free today. No credit card required. Upgrade when
              you&apos;re ready.
            </p>
            <div className="flex flex-col gap-4 sm:flex-row sm:justify-center">
              <button className="bg-background text-foreground hover:bg-muted focus-visible:ring-foreground/50 focus-visible:ring-offset-accent inline-flex h-12 items-center justify-center gap-2 rounded-lg px-8 text-base font-medium transition-all hover:-translate-y-px focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0 disabled:pointer-events-none disabled:opacity-50">
                Get started free
                <ArrowRight className="size-5" />
              </button>
              <a
                href="/pricing"
                className="border-accent-foreground/30 text-accent-foreground hover:bg-accent-foreground/10 focus-visible:ring-accent-foreground/50 focus-visible:ring-offset-accent inline-flex h-12 items-center justify-center gap-2 rounded-lg border bg-transparent px-8 text-base font-medium transition-all hover:-translate-y-px focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0"
              >
                View pricing
              </a>
            </div>
          </div>
        </div>
      </section>

      <MarketingFooter />
    </div>
  );
}
