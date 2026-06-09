import {
  Shield,
  Users,
  Lock,
  FileText,
  Clock,
  Globe,
  Eye,
  Key,
  Link,
  Timer,
  Zap,
  Code,
  Terminal,
  Webhook,
  Check,
} from "lucide-react";

const CATEGORIES = [
  {
    id: "security",
    title: "Security & Encryption",
    description: "Enterprise-grade security built into every layer",
    features: [
      {
        icon: Lock,
        name: "AES-256-GCM encryption",
        description:
          "Military-grade encryption at rest and in transit. Every secret is encrypted before storage with unique nonces.",
      },
      {
        icon: Users,
        name: "Tenant isolation",
        description:
          "Workspace-scoped data separation ensures your secrets never mix with other customers.",
      },
      {
        icon: Key,
        name: "Zero-knowledge architecture",
        description:
          "Encryption keys never leave our server environment. Not even our team can access your raw secrets.",
      },
      {
        icon: Shield,
        name: "Unique nonce per operation",
        description:
          "Each encryption uses a fresh 12-byte nonce, ensuring identical secrets encrypt differently.",
      },
    ],
  },
  {
    id: "sharing",
    title: "Secret Sharing",
    description: "Share secrets securely with your team and external partners",
    features: [
      {
        icon: Link,
        name: "Secure share links",
        description:
          "Generate time-limited links to share secrets with anyone, even without a Vaultly account.",
      },
      {
        icon: Timer,
        name: "Time-limited access",
        description:
          "Set expiration times on shared secrets. Links automatically expire after minutes, hours, or days.",
      },
      {
        icon: Lock,
        name: "Password-protected shares",
        description:
          "Add an optional password requirement for additional security on sensitive shares.",
      },
      {
        icon: Zap,
        name: "One-time access tokens",
        description:
          "Generate tokens that work once. Perfect for on-call rotations and emergency access.",
      },
    ],
  },
  {
    id: "access",
    title: "Access & Permissions",
    description: "Control who sees what with role-based access control",
    features: [
      {
        icon: Users,
        name: "Role-based access control",
        description:
          "Define roles (Owner, Admin, Member, Viewer) with granular permissions at the API layer.",
      },
      {
        icon: Globe,
        name: "Team workspaces",
        description:
          "Organize secrets into workspaces by team, project, or environment with clear boundaries.",
      },
      {
        icon: Eye,
        name: "Granular permissions",
        description:
          "Control access at the vault or secret level. Fine-tune who can read, write, or delete.",
      },
      {
        icon: Check,
        name: "Access requests",
        description:
          "Team members can request access to restricted vaults. Owners approve with one click.",
      },
    ],
  },
  {
    id: "audit",
    title: "Audit & Compliance",
    description: "Complete visibility into who accessed what and when",
    features: [
      {
        icon: FileText,
        name: "Immutable audit logs",
        description:
          "Every access is logged in an append-only ledger. Logs cannot be modified or deleted.",
      },
      {
        icon: Clock,
        name: "Full access history",
        description:
          "See who accessed which secret, when, and from which IP address. Complete historical trail.",
      },
      {
        icon: Shield,
        name: "SOC 2 principles",
        description:
          "Built with SOC 2 Type II principles in mind. Third-party audit planned for 2026.",
      },
      {
        icon: Users,
        name: "Data retention policies",
        description:
          "Configurable log retention. Free plans include 30 days; Pro plans include unlimited history.",
      },
    ],
  },
  {
    id: "developer",
    title: "Developer Experience",
    description: "Integrate Vaultly into your existing workflows",
    features: [
      {
        icon: Code,
        name: "REST API",
        description:
          "Full-featured API for programmatic access to secrets, vaults, and audit logs.",
      },
      {
        icon: Terminal,
        name: "CLI tool",
        description:
          "Command-line interface for quick secret retrieval in scripts and CI/CD pipelines.",
      },
      {
        icon: Webhook,
        name: "Webhooks",
        description:
          "Get notified when secrets are created, updated, or accessed. Integrates with Slack and Discord.",
      },
      {
        icon: Zap,
        name: "SDK availability",
        description:
          "Official SDKs for Python, Go, JavaScript, and Rust. Community contributions welcomed.",
      },
    ],
  },
];

export default function FeaturesPage() {
  return (
    <>
      <main className="flex-1">
        <div className="mx-auto max-w-6xl px-4 py-24 sm:px-6 lg:px-8">
          {/* Header */}
          <div className="mb-16 text-center">
            <h1 className="mb-4 text-4xl font-semibold tracking-tight sm:text-5xl">
              Features
            </h1>
            <p className="text-muted-foreground mx-auto max-w-2xl text-lg">
              Everything you need to secure, share, and monitor credentials
              across your team.
            </p>
          </div>

          {/* Quick nav */}
          <nav className="border-border bg-muted/30 mb-12 rounded-lg border p-6">
            <h2 className="text-muted-foreground mb-3 text-sm font-medium uppercase">
              Jump to category
            </h2>
            <div className="flex flex-wrap gap-x-6 gap-y-2">
              {CATEGORIES.map((category) => (
                <a
                  key={category.id}
                  href={`#${category.id}`}
                  className="text-muted-foreground hover:text-foreground text-sm transition-colors"
                >
                  {category.title}
                </a>
              ))}
            </div>
          </nav>

          {/* Categories */}
          {CATEGORIES.map((category) => (
            <section
              id={category.id}
              key={category.id}
              className="mb-20 scroll-mt-24"
            >
              <div className="mb-8">
                <h2 className="mb-2 text-2xl font-semibold tracking-tight">
                  {category.title}
                </h2>
                <p className="text-muted-foreground text-lg">
                  {category.description}
                </p>
              </div>

              <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
                {category.features.map((feature) => {
                  const Icon = feature.icon;
                  return (
                    <div
                      key={feature.name}
                      className="border-border bg-card hover:border-accent/30 rounded-xl border p-6 transition-colors"
                    >
                      <div className="bg-accent/10 text-accent mb-4 flex size-12 items-center justify-center rounded-lg">
                        <Icon className="size-6" strokeWidth={1.5} />
                      </div>
                      <h3 className="mb-2 font-semibold">{feature.name}</h3>
                      <p className="text-muted-foreground text-sm leading-relaxed">
                        {feature.description}
                      </p>
                    </div>
                  );
                })}
              </div>
            </section>
          ))}

          {/* CTA */}
          <div className="border-border bg-muted/30 mt-20 rounded-xl border p-12 text-center">
            <h2 className="mb-4 text-2xl font-semibold tracking-tight">
              Ready to secure your secrets?
            </h2>
            <p className="text-muted-foreground mb-8 text-lg">
              Start for free. No credit card required.
            </p>
            <a
              href="/signup"
              className="bg-accent text-accent-foreground hover:bg-accent-hover inline-flex h-12 items-center justify-center gap-2 rounded-lg px-8 text-base font-medium transition-all hover:-translate-y-px"
            >
              Get started free
            </a>
          </div>
        </div>
      </main>
    </>
  );
}
