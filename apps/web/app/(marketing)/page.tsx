import { Shield, Users, Zap, BarChart3, Eye, ArrowRight, Check, X, AlertCircle, ChevronRight, Lock, FileText, Server, Clock } from "lucide-react";
import { MarketingHeader, MarketingFooter } from "@/components/marketing";

export default function HomePage() {
  return (
    <div className="flex min-h-screen flex-col bg-background text-foreground antialiased">
      <MarketingHeader />

      {/* Hero Section - Committed emerald strategy */}
      <section className="relative overflow-hidden border-b border-border bg-accent/5">
        {/* Abstract background elements - increased emerald presence */}
        <div className="absolute inset-0 overflow-hidden">
          <div className="absolute -right-48 -top-48 size-[600px] rounded-full bg-accent/20 blur-[128px]"></div>
          <div className="absolute -left-32 -bottom-32 size-[500px] rounded-full bg-accent/15 blur-[96px]"></div>
          <div className="absolute left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2 size-[400px] rounded-full bg-accent/10 blur-[64px]"></div>
        </div>

        <div className="relative mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8 lg:py-32">
          <div className="grid gap-12 lg:grid-cols-12 lg:gap-8">
            {/* Left: Content */}
            <div className="lg:col-span-7 space-y-8">
              {/* Badge */}
              <div className="inline-flex items-center gap-2 rounded-full border border-accent/30 bg-accent/10 px-4 py-1.5">
                <span className="relative flex size-2">
                  <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-accent opacity-75"></span>
                  <span className="relative inline-flex size-2 rounded-full bg-accent"></span>
                </span>
                <span className="text-sm text-accent font-medium">
                  Now in early access — No credit card required
                </span>
              </div>

              {/* Headline */}
              <h1 className="text-4xl font-semibold leading-tight tracking-tight sm:text-5xl lg:text-6xl">
                Secure credential sharing for{" "}
                <span className="text-accent">engineering teams</span>
              </h1>

              {/* Subheadline */}
              <p className="max-w-2xl text-lg text-muted-foreground sm:text-xl">
                Stop sharing secrets through chat, email, or unencrypted spreadsheets.
                Encrypt, organize, and monitor access with full audit logging.
              </p>

              {/* CTAs with defined states */}
              <div className="flex flex-col gap-4 sm:flex-row">
                <button
                  className="group inline-flex h-12 items-center justify-center gap-2 rounded-lg bg-accent px-8 text-base font-medium text-accent-foreground transition-all hover:bg-accent-hover hover:-translate-y-px active:bg-accent-active active:translate-y-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:pointer-events-none disabled:opacity-50"
                  data-loading="false"
                >
                  <span className="group-enabled:hidden inline-flex items-center gap-2">
                    <svg className="animate-spin size-4" fill="none" viewBox="0 0 24 24">
                      <circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4" />
                      <path className="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z" />
                    </svg>
                    Creating workspace...
                  </span>
                  <span className="group-disabled:hidden inline-flex items-center gap-2">
                    Get started free
                    <ArrowRight className="size-5" />
                  </span>
                </button>
                <button
                  className="inline-flex h-12 items-center justify-center gap-2 rounded-lg border border-border bg-card px-8 text-base font-medium text-foreground transition-all hover:bg-muted hover:border-border-subtle hover:-translate-y-px active:translate-y-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:pointer-events-none disabled:opacity-50"
                  disabled
                >
                  <Zap className="size-5" />
                  View demo
                  <span className="ml-2 rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">Coming soon</span>
                </button>
              </div>

              {/* Trust indicators */}
              <div className="flex flex-col gap-6 pt-4 sm:flex-row sm:pt-8">
                <div className="flex items-center gap-3 text-muted-foreground">
                  <div className="flex size-8 items-center justify-center rounded-lg bg-accent/10">
                    <Shield className="size-4 text-accent" strokeWidth={1.5} />
                  </div>
                  <span className="text-sm">AES-256-GCM encryption</span>
                </div>
                <div className="flex items-center gap-3 text-muted-foreground">
                  <div className="flex size-8 items-center justify-center rounded-lg bg-accent/10">
                    <Eye className="size-4 text-accent" strokeWidth={1.5} />
                  </div>
                  <span className="text-sm">Full audit logging</span>
                </div>
                <div className="flex items-center gap-3 text-muted-foreground">
                  <div className="flex size-8 items-center justify-center rounded-lg bg-accent/10">
                    <Users className="size-4 text-accent" strokeWidth={1.5} />
                  </div>
                  <span className="text-sm">Role-based access control</span>
                </div>
              </div>
            </div>

            {/* Right: Visual element */}
            <div className="lg:col-span-5 flex items-center">
              <div className="relative w-full rounded-xl border border-accent/20 bg-card/80 p-6 shadow-lg">
                {/* Mock terminal/code window */}
                <div className="rounded-lg bg-muted/50 p-4 font-mono text-sm">
                  <div className="flex items-center gap-2 pb-3 border-b border-border-subtle">
                    <div className="flex gap-1.5">
                      <div className="size-3 rounded-full bg-error/80"></div>
                      <div className="size-3 rounded-full bg-warning/80"></div>
                      <div className="size-3 rounded-full bg-success/80"></div>
                    </div>
                    <span className="text-xs text-muted-foreground">vault-secret.yml</span>
                  </div>
                  <pre className="pt-3 text-xs leading-relaxed">
                    <span className="text-accent">api_key:</span>{" "}
                    <span className="text-muted-foreground">vaultly:encrypted:key</span>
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
                <div className="absolute -bottom-3 -right-3 rounded-lg border border-accent/20 bg-accent/10 px-4 py-2 backdrop-blur-sm">
                  <div className="flex items-center gap-2">
                    <Check className="size-4 text-accent" strokeWidth={2.5} />
                    <span className="text-sm font-medium text-accent">Vault encrypted</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Problem Section - Bento-style grid with emerald accents */}
      <section className="border-b border-border bg-muted/30">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="mx-auto max-w-3xl text-center mb-16">
            <div className="inline-flex items-center gap-2 rounded-full bg-error/10 px-3 py-1 mb-4">
              <X className="size-4 text-error" strokeWidth={2} />
              <span className="text-sm font-medium text-error">Security risk</span>
            </div>
            <h2 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
              Your secrets are leaking
            </h2>
            <p className="text-lg text-muted-foreground">
              Every time you share a password through Slack or a spreadsheet in Google Drive,
              you're creating a security vulnerability that will never expire.
            </p>
          </div>

          {/* Bento-style grid - varied card sizes */}
          <div className="grid gap-6 md:grid-auto-rows md:grid-cols-[repeat(auto-fit,minmax(280px,1fr))]">
            {/* Chat apps - full width card */}
            <div className="md:col-span-2 rounded-xl border border-error/20 bg-gradient-to-br from-error/5 to-transparent p-8">
              <div className="flex gap-6">
                <div className="flex size-16 shrink-0 items-center justify-center rounded-xl bg-error/10 text-error">
                  <X className="size-8" strokeWidth={2} />
                </div>
                <div className="flex-1">
                  <h3 className="mb-3 text-xl font-medium">Chat applications</h3>
                  <p className="text-muted-foreground leading-relaxed mb-4">
                    Messages in Slack, Discord, and Teams are searchable, forwardable, and never expire.
                    Once shared, you lose all control.
                  </p>
                  <div className="flex flex-wrap gap-3">
                    <span className="rounded-lg bg-muted px-3 py-1 text-xs text-muted-foreground">Searchable history</span>
                    <span className="rounded-lg bg-muted px-3 py-1 text-xs text-muted-foreground">Forwardable</span>
                    <span className="rounded-lg bg-muted px-3 py-1 text-xs text-muted-foreground">No expiry</span>
                  </div>
                </div>
              </div>
            </div>

            {/* Spreadsheets - standard card */}
            <div className="rounded-xl border border-border bg-card p-6 hover:border-warning/30 transition-colors">
              <div className="mb-4 flex size-12 items-center justify-center rounded-lg bg-warning/10 text-warning">
                <X className="size-6" strokeWidth={2} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Shared spreadsheets</h3>
              <p className="text-muted-foreground text-sm leading-relaxed">
                Google Sheets and Excel files have access controls that can be accidentally widened.
              </p>
            </div>

            {/* Email - standard card */}
            <div className="rounded-xl border border-border bg-card p-6 hover:border-error/30 transition-colors">
              <div className="mb-4 flex size-12 items-center justify-center rounded-lg bg-error/10 text-error">
                <X className="size-6" strokeWidth={2} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Email and docs</h3>
              <p className="text-muted-foreground text-sm leading-relaxed">
                Email threads and Google Docs create fragmented trails that can't be audited or revoked.
              </p>
            </div>
          </div>
        </div>
      </section>

      {/* Security Stats Section - Replaces placeholder social proof */}
      <section className="border-b border-border bg-accent/10">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 lg:px-8">
          <div className="grid gap-8 sm:grid-cols-2 lg:grid-cols-4">
            {[
              { icon: Lock, label: "Encryption", value: "AES-256-GCM" },
              { icon: FileText, label: "Audit log", value: "Immutable" },
              { icon: Server, label: "Storage", value: "Encrypted at rest" },
              { icon: Shield, label: "Access", value: "Role-based" },
            ].map((stat, i) => (
              <div key={i} className="text-center">
                <div className="mb-3 inline-flex size-12 items-center justify-center rounded-xl bg-accent/20 text-accent">
                  <stat.icon className="size-6" strokeWidth={1.5} />
                </div>
                <p className="mb-1 text-sm font-medium text-muted-foreground">{stat.label}</p>
                <p className="text-lg font-semibold">{stat.value}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Features Section - Bento-style grid with emerald emphasis */}
      <section id="features" className="border-b border-border">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="mb-16 text-center">
            <div className="inline-flex items-center gap-2 rounded-full bg-accent/10 px-3 py-1 mb-4">
              <Check className="size-4 text-accent" strokeWidth={2} />
              <span className="text-sm font-medium text-accent">Core features</span>
            </div>
            <h2 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
              Built for how engineering teams actually work
            </h2>
            <p className="max-w-2xl mx-auto text-lg text-muted-foreground">
              Not a generic password manager. A credential platform designed for the
              environments where you build, deploy, and operate.
            </p>
          </div>

          {/* Bento-style grid - varied sizes with emerald highlights */}
          <div className="grid gap-6 md:grid-cols-2 lg:grid-cols-3 auto-rows-auto">
            {/* Encryption - large featured card */}
            <div className="lg:col-span-2 rounded-xl border-2 border-accent/30 bg-gradient-to-br from-accent/10 to-transparent p-8">
              <div className="flex gap-6">
                <div className="flex size-16 shrink-0 items-center justify-center rounded-xl bg-accent text-accent-foreground">
                  <Lock className="size-8" strokeWidth={1.5} />
                </div>
                <div className="flex-1">
                  <div className="mb-2 inline-flex items-center gap-2 rounded-full bg-accent/20 px-3 py-1">
                    <span className="text-xs font-medium text-accent">Foundation</span>
                  </div>
                  <h3 className="mb-3 text-2xl font-medium">End-to-end encryption</h3>
                  <p className="text-muted-foreground leading-relaxed mb-4">
                    AES-256-GCM encryption at the application layer. Secrets encrypted before storage,
                    decrypted only on authorized retrieval. The encryption key never leaves the server environment.
                  </p>
                  <div className="flex items-center gap-2 text-sm font-medium text-accent">
                    <span>Zero knowledge architecture</span>
                    <ChevronRight className="size-4" />
                  </div>
                </div>
              </div>
            </div>

            {/* Audit log - tall card */}
            <div className="rounded-xl border border-border bg-card p-6 hover:border-accent/20 transition-all">
              <div className="mb-4 flex size-12 items-center justify-center rounded-lg bg-accent/10 text-accent">
                <Shield className="size-6" strokeWidth={1.5} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Audit everything</h3>
              <p className="text-muted-foreground text-sm leading-relaxed mb-4">
                Every interaction logged. View who accessed what, when, and from where.
              </p>
              <div className="rounded-lg bg-muted/50 p-3 font-mono text-xs">
                <span className="text-muted-foreground">user@example.com</span>
                <span className="text-accent"> accessed </span>
                <span className="text-muted-foreground">prod-db</span>
                <span className="text-muted-foreground"> at 2026-05-28T14:32:11Z</span>
              </div>
            </div>

            {/* Team access */}
            <div className="rounded-xl border border-border bg-card p-6 hover:border-accent/20 transition-all">
              <div className="mb-4 flex size-12 items-center justify-center rounded-lg bg-accent/10 text-accent">
                <Users className="size-6" strokeWidth={1.5} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Team access control</h3>
              <p className="text-muted-foreground text-sm leading-relaxed mb-4">
                Grant access by vault or by secret. Members request access, admins approve.
              </p>
              <div className="inline-flex items-center gap-2 text-xs font-medium text-accent">
                <span>Granular permissions</span>
                <ChevronRight className="size-3" />
              </div>
            </div>

            {/* Secret expiry - wide card */}
            <div className="md:col-span-2 rounded-xl border border-border bg-card p-6 hover:border-accent/20 transition-all">
              <div className="flex gap-6">
                <div className="flex size-12 shrink-0 items-center justify-center rounded-lg bg-accent/10 text-accent">
                  <Clock className="size-6" strokeWidth={1.5} />
                </div>
                <div className="flex-1">
                  <h3 className="mb-2 text-lg font-medium">Secret expiry</h3>
                  <p className="text-muted-foreground text-sm leading-relaxed mb-4">
                    Set optional expiry dates. Get automatic reminders before credentials expire.
                    Never let a stale API key cause an outage.
                  </p>
                  <div className="flex items-center gap-4 text-xs">
                    <div className="flex items-center gap-1.5 text-warning">
                      <Clock className="size-3" />
                      <span>Expires in 3 days</span>
                    </div>
                    <div className="flex items-center gap-1.5 text-success">
                      <Check className="size-3" />
                      <span>Active</span>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            {/* Version history */}
            <div className="rounded-xl border border-border bg-card p-6 hover:border-accent/20 transition-all">
              <div className="mb-4 flex size-12 items-center justify-center rounded-lg bg-accent/10 text-accent">
                <BarChart3 className="size-6" strokeWidth={1.5} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Version history</h3>
              <p className="text-muted-foreground text-sm leading-relaxed mb-4">
                Every save creates a new version. Restore previous versions with one click.
              </p>
              <div className="inline-flex items-center gap-2 text-xs font-medium text-accent">
                <span>Unlimited history on Pro</span>
                <ChevronRight className="size-3" />
              </div>
            </div>

            {/* Secure sharing */}
            <div className="rounded-xl border border-border bg-card p-6 hover:border-accent/20 transition-all">
              <div className="mb-4 flex size-12 items-center justify-center rounded-lg bg-accent/10 text-accent">
                <Eye className="size-6" strokeWidth={1.5} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Secure sharing</h3>
              <p className="text-muted-foreground text-sm leading-relaxed mb-4">
                Generate secure share links with optional password protection.
              </p>
              <div className="inline-flex items-center gap-2 text-xs font-medium text-accent">
                <span>Time-limited access</span>
                <ChevronRight className="size-3" />
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Security Section - Enhanced with emerald */}
      <section id="security" className="border-b border-border bg-muted/20">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="grid gap-12 lg:grid-cols-2">
            <div>
              <div className="inline-flex items-center gap-2 rounded-full bg-accent/10 px-3 py-1 mb-4">
                <Shield className="size-4 text-accent" strokeWidth={2} />
                <span className="text-sm font-medium text-accent">Security first</span>
              </div>
              <h2 className="mb-4 text-3xl font-semibold tracking-tight">
                Security isn't a feature. It's the foundation.
              </h2>
              <p className="text-lg text-muted-foreground mb-8">
                We encrypt secrets at the application layer using AES-256-GCM before they
                ever touch storage. The encryption key never leaves the server environment.
              </p>

              <div className="space-y-4">
                {[
                  "AES-256-GCM encryption at rest",
                  "Unique nonce per encryption operation",
                  "No field-level encryption — single encrypted blob per version",
                  "Append-only audit log with immutable entries",
                  "Role-based access control enforced at service layer",
                  "Workspace-scoped tenant isolation"
                ].map((item, i) => (
                  <div key={i} className="flex items-start gap-3 p-3 rounded-lg bg-card border border-border">
                    <Check className="size-5 text-accent mt-0.5 shrink-0" strokeWidth={2.5} />
                    <span className="text-sm leading-relaxed">{item}</span>
                  </div>
                ))}
              </div>
            </div>

            <div className="flex items-center">
              <div className="w-full rounded-xl border border-accent/20 bg-card p-6">
                <h3 className="mb-4 font-semibold flex items-center gap-2">
                  <AlertCircle className="size-5 text-accent" strokeWidth={2} />
                  <span>Encryption architecture</span>
                </h3>
                <div className="rounded-lg bg-accent/5 p-4 font-mono text-xs leading-relaxed text-muted-foreground">
                  <span className="text-accent">INPUT:</span> <span className="text-foreground">plaintext_secret_value</span>
                  {"\n"}
                  {"\n"}
                  <span className="text-accent">1.</span> Generate unique 12-byte nonce
                  {"\n"}
                  <span className="text-accent">2.</span> Encrypt with AES-256-GCM
                  {"\n"}
                  <span className="text-accent">3.</span> Format: <span className="text-foreground">base64(nonce || ciphertext)</span>
                  {"\n"}
                  {"\n"}
                  <span className="text-accent">OUTPUT:</span> <span className="text-foreground">encrypted_blob (stored in DB)</span>
                  {"\n\n"}
                  <span className="text-success">✓ Key never leaves server</span>
                  {"\n"}
                  <span className="text-success">✓ Nonce unique per operation</span>
                  {"\n"}
                  <span className="text-success">✓ Integrity via GCM auth tag</span>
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
            <h2 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl text-accent-foreground">
              Ready to secure your secrets?
            </h2>
            <p className="mb-10 text-lg text-accent-foreground/80">
              Start free today. No credit card required. Upgrade when you're ready.
            </p>
            <div className="flex flex-col gap-4 sm:flex-row sm:justify-center">
              <button className="inline-flex h-12 items-center justify-center gap-2 rounded-lg bg-background px-8 text-base font-medium text-foreground transition-all hover:bg-muted hover:-translate-y-px active:translate-y-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-foreground/50 focus-visible:ring-offset-2 focus-visible:ring-offset-accent disabled:pointer-events-none disabled:opacity-50">
                Get started free
                <ArrowRight className="size-5" />
              </button>
              <a
                href="/pricing"
                className="inline-flex h-12 items-center justify-center gap-2 rounded-lg border border-accent-foreground/30 bg-transparent px-8 text-base font-medium text-accent-foreground transition-all hover:bg-accent-foreground/10 hover:-translate-y-px active:translate-y-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent-foreground/50 focus-visible:ring-offset-2 focus-visible:ring-offset-accent"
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
