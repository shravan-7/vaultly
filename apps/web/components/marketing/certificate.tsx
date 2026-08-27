import Link from "next/link";

export interface CertificateProps {
  tier: "free" | "pro";
  tagline: string;
  price: string;
  priceNote: string;
  limits: Array<[string, string]>;
  cta: { href: string; label: string };
  footnote?: string;
}

/**
 * Certificate - A plan card, as stamped postal stock
 *
 * Free prints on hatch-strong with a perf strip and carries the filled
 * seal — it is the action, and it is real today. Pro takes the
 * double-rule indigo frame (the inset before:-border is the tier
 * marker from DESIGN.md); the frame marks the tier, not the fill.
 */
export function Certificate({
  tier,
  tagline,
  price,
  priceNote,
  limits,
  cta,
  footnote,
}: CertificateProps) {
  const pro = tier === "pro";
  return (
    <div
      className={
        pro
          ? // Double-rule certificate frame (the inset before:-border) is
            // the Pro tier marker from DESIGN.md
            "border-env-indigo bg-env-indigo-wash before:border-env-indigo-line relative flex flex-col rounded-sm border p-8 before:pointer-events-none before:absolute before:inset-[5px] before:rounded-sm before:border"
          : "env-hatch-strong border-env-line flex flex-col rounded-sm border p-8"
      }
    >
      <div className="flex items-start justify-between gap-4">
        <div>
          <h3 className="text-xl font-semibold">{pro ? "Pro" : "Free"}</h3>
          <p className="text-env-cream-dim mt-1 text-[13px]">{tagline}</p>
        </div>
        <span
          className={`env-num rounded-sm border px-2.5 py-1 text-[10px] tracking-[0.18em] uppercase ${
            pro
              ? "border-env-indigo-line text-env-cream-strong"
              : "border-env-line text-env-cream-dim"
          }`}
        >
          {pro ? "unlimited" : "no card"}
        </span>
      </div>
      <div className="env-num mt-6 flex items-baseline gap-2">
        <span className="text-4xl font-semibold tracking-tight">{price}</span>
        <span className="text-env-cream-dim text-sm">{priceNote}</span>
      </div>
      <dl className="env-num border-env-line-soft mt-6 space-y-0 border-t text-[12.5px]">
        {limits.map(([term, value]) => (
          <div
            key={term}
            className="border-env-line-soft flex items-baseline justify-between gap-6 border-b py-2.5"
          >
            <dt className={pro ? "text-env-cream-strong" : "text-env-cream-mid"}>{term}</dt>
            <dd className="text-env-cream">{value}</dd>
          </div>
        ))}
      </dl>
      {footnote && <p className="env-label mt-4">{footnote}</p>}
      <div className="mt-auto pt-8">
        {pro ? (
          <Link
            href={cta.href}
            className="env-num border-env-cream-dim hover:bg-env-cream-faint inline-flex h-12 items-center justify-center rounded-sm border px-6 text-sm font-semibold tracking-wide transition-colors"
          >
            {cta.label}
          </Link>
        ) : (
          <>
            <div className="env-perf h-3.5" aria-hidden />
            <Link
              href={cta.href}
              className="bg-env-indigo text-env-cream hover:bg-env-indigo-bright mt-5 inline-flex h-12 items-center justify-center rounded-sm px-6 text-sm font-semibold tracking-wide transition-colors"
            >
              {cta.label}
            </Link>
          </>
        )}
      </div>
    </div>
  );
}
