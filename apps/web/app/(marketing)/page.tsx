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
  Globe,
} from "lucide-react";

export default function HomePage() {
  return (
    <>
      {/* Hero Section */}
      <section className="border-border bg-background relative overflow-hidden border-b">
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
                  Now in early access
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

              {/* CTAs */}
              <div className="flex flex-col gap-4 sm:flex-row">
                <a
                  href="/signup"
                  className="group bg-accent text-accent-foreground hover:bg-accent-hover active:bg-accent-active focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-12 items-center justify-center gap-2 rounded-lg px-8 text-base font-medium transition-all hover:-translate-y-px focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0"
                >
                  Get started free
                  <ArrowRight className="size-5" />
                </a>
                <a
                  href="#features"
                  className="border-border bg-card text-foreground hover:bg-muted hover:border-border-subtle focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-12 items-center justify-center gap-2 rounded-lg border px-8 text-base font-medium transition-all hover:-translate-y-px focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0"
                >
                  See how it works
                  <ChevronRight className="size-5" />
                </a>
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
              <div className="border-accent/20 bg-card relative w-full rounded-xl border p-6 shadow-lg">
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

      {/* Problem Section */}
      <section className="border-border bg-muted/30 border-b">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="mx-auto mb-16 max-w-3xl text-center">
            <h2 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
              Your secrets are leaking
            </h2>
            <p className="text-muted-foreground text-lg">
              Every time you share a password through Slack or a spreadsheet in
              Google Drive, you&apos;re creating a security vulnerability that
              will never expire.
            </p>
          </div>

          {/* Bento-style grid */}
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

            {/* Spreadsheets */}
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

            {/* Email */}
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

      {/* How It Works Section - New section to break the pattern */}
      <section className="border-border border-b">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="mb-16 text-center">
            <h2 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
              How Vaultly works
            </h2>
            <p className="text-muted-foreground mx-auto max-w-2xl text-lg">
              Three steps to secure credential sharing
            </p>
          </div>

          <div className="mx-auto grid max-w-5xl gap-8 lg:grid-cols-3">
            {[
              {
                step: "01",
                title: "Store your secrets",
                description:
                  "Add API keys, database credentials, and environment variables to encrypted vaults organized by project and environment.",
                icon: Lock,
              },
              {
                step: "02",
                title: "Share with your team",
                description:
                  "Grant access to entire vaults or individual secrets. Team members request access, admins approve.",
                icon: Users,
              },
              {
                step: "03",
                title: "Monitor everything",
                description:
                  "Every access is logged. See who retrieved what, when, and from where. Revoke access instantly.",
                icon: Eye,
              },
            ].map((item) => (
              <div key={item.step} className="relative">
                <div className="text-muted-foreground mb-4 text-5xl font-light opacity-20">
                  {item.step}
                </div>
                <div className="bg-accent/10 text-accent mb-4 flex size-12 items-center justify-center rounded-lg">
                  <item.icon className="size-6" strokeWidth={1.5} />
                </div>
                <h3 className="mb-2 text-xl font-medium">{item.title}</h3>
                <p className="text-muted-foreground text-sm leading-relaxed">
                  {item.description}
                </p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Features Section */}
      <section id="features" className="border-border bg-muted/20 border-b">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="mb-16 text-center">
            <h2 className="mb-4 text-3xl font-semibold tracking-tight sm:text-4xl">
              Built for how engineering teams actually work
            </h2>
            <p className="text-muted-foreground mx-auto max-w-2xl text-lg">
              Not a generic password manager. A credential platform designed for
              the environments where you build, deploy, and operate.
            </p>
          </div>

          {/* Bento-style grid */}
          <div className="grid auto-rows-auto gap-6 md:grid-cols-2 lg:grid-cols-3">
            {/* Encryption - large featured card */}
            <div className="border-accent/30 from-accent/10 rounded-xl border-2 bg-gradient-to-br to-transparent p-8 lg:col-span-2">
              <div className="flex gap-6">
                <div className="bg-accent text-accent-foreground flex size-16 shrink-0 items-center justify-center rounded-xl">
                  <Lock className="size-8" strokeWidth={1.5} />
                </div>
                <div className="flex-1">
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

            {/* Audit log */}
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
            </div>

            {/* Secure sharing */}
            <div className="border-border bg-card hover:border-accent/20 rounded-xl border p-6 transition-all">
              <div className="bg-accent/10 text-accent mb-4 flex size-12 items-center justify-center rounded-lg">
                <Eye className="size-6" strokeWidth={1.5} />
              </div>
              <h3 className="mb-2 text-lg font-medium">Secure sharing</h3>
              <p className="text-muted-foreground mb-4 text-sm leading-relaxed">
                Generate secure share links with optional password protection
                and time-limited access.
              </p>
              <div className="text-accent inline-flex items-center gap-2 text-xs font-medium">
                <span>Time-limited access</span>
                <ChevronRight className="size-3" />
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Security Section - Technical depth */}
      <section id="security" className="border-border border-b">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="grid gap-12 lg:grid-cols-2">
            <div>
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
                  "Single encrypted blob per version",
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

      {/* Trust Section - Replaces stats section */}
      <section className="border-border bg-muted/20 border-b">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 lg:px-8">
          <div className="mx-auto mb-12 max-w-3xl text-center">
            <h2 className="mb-4 text-2xl font-semibold tracking-tight sm:text-3xl">
              Enterprise-grade security
            </h2>
            <p className="text-muted-foreground text-lg">
              Built to meet the security requirements of modern engineering
              teams
            </p>
          </div>

          <div className="grid gap-8 sm:grid-cols-2 lg:grid-cols-4">
            {[
              {
                icon: Lock,
                title: "AES-256-GCM",
                description: "Military-grade encryption at rest and in transit",
              },
              {
                icon: FileText,
                title: "Immutable Audit",
                description:
                  "Append-only logs that cannot be modified or deleted",
              },
              {
                icon: Server,
                title: "Tenant Isolation",
                description: "Workspace-scoped data separation",
              },
              {
                icon: Shield,
                title: "Access Control",
                description: "Role-based permissions enforced at the API layer",
              },
            ].map((feature, i) => (
              <div key={i} className="text-center">
                <div className="bg-accent/20 text-accent mb-3 inline-flex size-12 items-center justify-center rounded-xl">
                  <feature.icon className="size-6" strokeWidth={1.5} />
                </div>
                <h3 className="mb-1 text-base font-semibold">
                  {feature.title}
                </h3>
                <p className="text-muted-foreground text-sm">
                  {feature.description}
                </p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* CTA Section */}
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
              <a
                href="/signup"
                className="bg-background text-foreground hover:bg-muted focus-visible:ring-foreground/50 focus-visible:ring-offset-accent inline-flex h-12 items-center justify-center gap-2 rounded-lg px-8 text-base font-medium transition-all hover:-translate-y-px focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0"
              >
                Get started free
                <ArrowRight className="size-5" />
              </a>
              <a
                href="/pricing"
                className="border-accent-foreground/30 text-accent-foreground hover:bg-accent-foreground/10 focus-visible:ring-accent-foreground/50 focus-visible:ring-offset-accent inline-flex h-12 items-center justify-center gap-2 rounded-lg border bg-transparent px-8 text-base font-medium transition-all hover:-translate-y-px focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
              >
                View pricing
              </a>
            </div>
          </div>
        </div>
      </section>
    </>
  );
}
