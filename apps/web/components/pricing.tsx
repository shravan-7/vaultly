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
      "Community support",
    ],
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
      "Advanced filtering and search",
    ],
  },
];

export function Pricing() {
  return (
    <div className="mx-auto grid max-w-4xl gap-8 md:grid-cols-2">
      {plans.map((plan) => (
        <div
          key={plan.name}
          className={`rounded-xl p-8 ${
            plan.highlighted
              ? "border-accent bg-card relative border-2"
              : "border-border bg-card border"
          }`}
        >
          {plan.highlighted && (
            <div className="bg-accent text-accent-foreground absolute -top-3 left-1/2 -translate-x-1/2 rounded-full px-4 py-1 text-xs font-medium">
              Recommended
            </div>
          )}

          <div className="mb-6">
            <h3 className="mb-2 text-lg font-semibold">{plan.name}</h3>
            <p className="text-muted-foreground text-sm">{plan.description}</p>
          </div>

          <div className="mb-6">
            <span className="text-4xl font-semibold">{plan.price}</span>
            <span className="text-muted-foreground">{plan.priceUnit}</span>
          </div>

          <ul className="mb-8 space-y-3">
            {plan.features.map((feature) => (
              <li key={feature} className="flex items-start gap-3 text-sm">
                <Check
                  className="text-accent mt-0.5 size-4 shrink-0"
                  strokeWidth={2.5}
                />
                <span>{feature}</span>
              </li>
            ))}
          </ul>

          <button
            className={`inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg px-6 text-sm font-medium transition-all ${
              plan.highlighted
                ? "bg-accent text-accent-foreground hover:bg-accent-hover active:bg-accent-active hover:-translate-y-px active:translate-y-0"
                : "border-border bg-card text-foreground hover:bg-muted hover:border-border-subtle border"
            } focus-visible:ring-accent/50 focus-visible:ring-offset-background focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none`}
          >
            {plan.name === "Free" ? (
              "Get started free"
            ) : (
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
