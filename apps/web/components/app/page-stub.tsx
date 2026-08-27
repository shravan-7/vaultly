import { Construction } from "lucide-react";

/**
 * PageStub - an honest pending surface
 *
 * Used by the not-yet-built app pages. States plainly that the surface
 * is not built and prints what is planned for it - no invented data,
 * no fabricated rows.
 */

interface PageStubProps {
  title: string;
  /** One truthful sentence about what this surface will be. */
  description: string;
  /** Planned capabilities, listed in the order they'll matter. */
  planned: string[];
}

export function PageStub({ title, description, planned }: PageStubProps) {
  return (
    <div className="mx-auto max-w-3xl">
      <h1 className="text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
        {title}
      </h1>
      <p className="text-env-cream-mid mt-2.5 max-w-[52ch] text-[15px] leading-relaxed">
        {description}
      </p>

      <div className="bg-env-ink-2 border-env-line mt-8 rounded-sm border p-6 sm:p-8">
        <div className="flex items-start gap-4">
          <span
            aria-hidden="true"
            className="border-env-indigo-line bg-env-indigo-wash text-env-indigo-bright flex size-10 shrink-0 items-center justify-center rounded-sm border"
          >
            <Construction size={18} strokeWidth={1.75} />
          </span>
          <div className="min-w-0">
            <h2 className="text-env-cream text-[15px] font-semibold">Not built yet</h2>
            <p className="text-env-cream-mid mt-1 max-w-[52ch] text-[13px] leading-relaxed">
              This surface is still under construction. What lands here:
            </p>
          </div>
        </div>
        <ul className="border-env-line-soft mt-6 border-t">
          {planned.map((item) => (
            <li key={item} className="border-env-line-soft flex items-center gap-3 border-b py-3">
              <span
                aria-hidden="true"
                className="bg-env-indigo-bright size-1.5 shrink-0 rounded-full"
              />
              <span className="text-env-cream-strong text-[13px] leading-relaxed">{item}</span>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
