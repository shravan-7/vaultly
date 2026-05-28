import { Check } from "lucide-react";

const plans = [
  {
    name: "Free",
    description: "For individuals and small teams getting started.",
    price: "$0",
    priceUnit: "/month",
    highlighted: false,
    features: [
      "1 vault per workspace",
      "20 secrets per vault",
      "30-day version retention",
      "30-day audit log history",
      "5 members per workspace",
      "3 active share links",
      "Community support"
    ]
  },
  {
    name: "Pro",
    description: "For growing teams that need more power and flexibility.",
    price: "$12",
    priceUnit: "/user/month",
    highlighted: true,
    features: [
      "Unlimited vaults",
      "Unlimited secrets",
      "Unlimited version history",
      "Unlimited audit log history",
      "Unlimited members",
      "Unlimited share links",
      "Priority support",
      "Vault exports to S3",
      "Custom retention windows",
      "Advanced filtering and search"
    ]
  }
];

export function Pricing() {
  return (
    <div className="grid gap-8 max-w-4xl mx-auto md:grid-cols-2">
      {plans.map((plan) => (
        <div
          key={plan.name}
          className={`rounded-xl p-8 ${
            plan.highlighted
              ? "border-2 border-accent bg-card relative"
              : "border border-border bg-card"
          }`}
        >
          {plan.highlighted && (
            <div className="absolute -top-3 left-1/2 -translate-x-1/2 rounded-full bg-accent px-4 py-1 text-xs font-medium text-accent-foreground">
              Recommended
            </div>
          )}

          <div className="mb-6">
            <h3 className="text-lg font-semibold mb-2">{plan.name}</h3>
            <p className="text-muted-foreground text-sm">{plan.description}</p>
          </div>

          <div className="mb-6">
            <span className="text-4xl font-semibold">{plan.price}</span>
            <span className="text-muted-foreground">{plan.priceUnit}</span>
          </div>

          <ul className="mb-8 space-y-3">
            {plan.features.map((feature) => (
              <li key={feature} className="flex items-start gap-3 text-sm">
                <Check className="size-4 text-accent mt-0.5 shrink-0" strokeWidth={2.5} />
                <span>{feature}</span>
              </li>
            ))}
          </ul>

          <button
            className={`w-full inline-flex h-11 items-center justify-center gap-2 rounded-lg px-6 text-sm font-medium transition-all ${
              plan.highlighted
                ? "bg-accent text-accent-foreground hover:bg-accent-hover hover:-translate-y-px active:bg-accent-active active:translate-y-0"
                : "border border-border bg-card text-foreground hover:bg-muted hover:border-border-subtle"
            } focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background`}
          >
            {plan.name === "Free" ? "Get started free" : (
              <>
                Start 14-day trial
                <span className="size-4">→</span>
              </>
            )}
          </button>
        </div>
      ))}
    </div>
  );
}
