import { Construction } from "lucide-react";
import { PageHeader } from "./page-header";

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
      <PageHeader title={title} description={description} />

      <div className="bg-panel border-border mt-8 rounded-lg border p-6 sm:p-8">
        <div className="flex items-start gap-4">
          <span
            aria-hidden="true"
            className="border-sage-line bg-sage-wash text-sage flex size-10 shrink-0 items-center justify-center rounded-sm border"
          >
            <Construction size={18} strokeWidth={1.75} />
          </span>
          <div className="min-w-0">
            <h2 className="text-foreground text-[15px] font-semibold">Not built yet</h2>
            <p className="text-muted-foreground mt-1 max-w-[52ch] text-[13px] leading-relaxed">
              This surface is still under construction. What lands here:
            </p>
          </div>
        </div>
        <ul className="border-border-subtle mt-6 border-t">
          {planned.map((item) => (
            <li key={item} className="border-border-subtle flex items-center gap-3 border-b py-3">
              <span aria-hidden="true" className="bg-sage size-1.5 shrink-0 rounded-full" />
              <span className="text-foreground text-[13px] leading-relaxed">{item}</span>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
