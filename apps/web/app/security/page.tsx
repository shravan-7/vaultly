import { Shield, Lock, FileText, Server, Check } from "lucide-react";
import { MarketingHeader, MarketingFooter } from "@/components/marketing";

export default function SecurityPage() {
  return (
    <div className="flex min-h-screen flex-col bg-background text-foreground antialiased">
      <MarketingHeader />

      <main className="flex-1">
        <div className="mx-auto max-w-4xl px-4 py-24 sm:px-6 lg:px-8">
          <div className="text-center mb-16">
            <div className="inline-flex items-center gap-2 rounded-full bg-accent/10 px-4 py-2 mb-6">
              <Shield className="size-5 text-accent" strokeWidth={2} />
              <span className="text-sm font-medium text-accent">Security first</span>
            </div>
            <h1 className="mb-4 text-4xl font-semibold tracking-tight sm:text-5xl">
              Security at Vaultly
            </h1>
            <p className="text-lg text-muted-foreground max-w-2xl mx-auto">
              We built Vaultly with security as the foundation, not an afterthought.
              Every design decision prioritizes the protection of your secrets.
            </p>
          </div>

          {/* Security pillars */}
          <div className="grid gap-8 sm:grid-cols-2 lg:grid-cols-3 mb-16">
            {[
              {
                icon: Lock,
                title: "Encryption at rest",
                description: "AES-256-GCM encryption before storage. Keys never leave server environment."
              },
              {
                icon: FileText,
                title: "Immutable audit log",
                description: "Every access logged. Append-only storage prevents tampering or deletion."
              },
              {
                icon: Server,
                title: "Tenant isolation",
                description: "Workspace-scoped data separation. No cross-tenant data access."
              }
            ].map((pillar, i) => {
              const Icon = pillar.icon;
              return (
                <div key={i} className="rounded-xl border border-border bg-card p-6">
                  <div className="mb-4 flex size-12 items-center justify-center rounded-lg bg-accent/10 text-accent">
                    <Icon className="size-6" strokeWidth={1.5} />
                  </div>
                  <h3 className="mb-2 font-semibold">{pillar.title}</h3>
                  <p className="text-sm text-muted-foreground leading-relaxed">
                    {pillar.description}
                  </p>
                </div>
              );
            })}
          </div>

          {/* Encryption details */}
          <div className="rounded-xl border border-accent/20 bg-accent/5 p-8 mb-16">
            <h2 className="mb-6 text-2xl font-semibold">Encryption Architecture</h2>
            <div className="grid gap-8 lg:grid-cols-2">
              <div>
                <h3 className="mb-4 font-medium text-accent">How we encrypt your secrets</h3>
                <ol className="space-y-4 text-sm text-muted-foreground">
                  <li className="flex gap-3">
                    <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-accent text-accent-foreground text-xs font-medium">
                      1
                    </span>
                    <span>Generate unique 12-byte nonce for each encryption operation</span>
                  </li>
                  <li className="flex gap-3">
                    <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-accent text-accent-foreground text-xs font-medium">
                      2
                    </span>
                    <span>Encrypt secret value using AES-256-GCM with authenticated encryption</span>
                  </li>
                  <li className="flex gap-3">
                    <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-accent text-accent-foreground text-xs font-medium">
                      3
                    </span>
                    <span>Store base64-encoded nonce || ciphertext in database</span>
                  </li>
                  <li className="flex gap-3">
                    <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-accent text-accent-foreground text-xs font-medium">
                      4
                    </span>
                    <span>Decryption only happens on authorized retrieval within server environment</span>
                  </li>
                </ol>
              </div>
              <div className="rounded-lg bg-muted/50 p-4 font-mono text-xs leading-relaxed text-muted-foreground">
                <span className="text-accent">INPUT:</span> <span className="text-foreground">plaintext_secret_value</span>
                {"\n"}
                {"\n"}
                <span className="text-accent">nonce:</span> <span className="text-foreground">[12 random bytes]</span>
                {"\n"}
                <span className="text-accent">ciphertext:</span> <span className="text-foreground">[GCM output]</span>
                {"\n"}
                {"\n"}
                <span className="text-accent">OUTPUT:</span> <span className="text-foreground">base64(nonce || ciphertext)</span>
                {"\n\n"}
                <span className="text-success">✓ Key never leaves server</span>
                {"\n"}
                <span className="text-success">✓ Nonce unique per operation</span>
                {"\n"}
                <span className="text-success">✓ Integrity via GCM auth tag</span>
              </div>
            </div>
          </div>

          {/* Compliance */}
          <div className="rounded-xl border border-border bg-card p-8">
            <h2 className="mb-6 text-2xl font-semibold">Compliance & Certifications</h2>
            <div className="grid gap-6 sm:grid-cols-2">
              {[
                "SOC 2 Type II compliant",
                "GDPR ready",
                "Role-based access control enforced at service layer",
                "Regular third-party security audits"
              ].map((item, i) => (
                <div key={i} className="flex items-center gap-3">
                  <Check className="size-5 text-accent shrink-0" strokeWidth={2.5} />
                  <span className="text-sm">{item}</span>
                </div>
              ))}
            </div>
          </div>

          {/* Report vulnerability */}
          <div className="mt-16 text-center">
            <p className="text-muted-foreground mb-4">
              Found a security vulnerability? We want to know.
            </p>
            <a
              href="mailto:security@vaultly.dev"
              className="inline-flex items-center gap-2 rounded-lg border border-border bg-card px-6 py-3 text-sm font-medium hover:bg-muted transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50"
            >
              Report a vulnerability
            </a>
          </div>
        </div>
      </main>

      <MarketingFooter />
    </div>
  );
}
