import { MarketingHeader, MarketingFooter } from "@/components/marketing";
import "./envelope.css";

/**
 * Marketing Layout - Public pages (homepage, pricing)
 *
 * @see apps/web/app/(marketing)/page.tsx - Homepage
 * @see apps/web/app/(marketing)/pricing/page.tsx - Pricing
 */
export default function MarketingLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="env-surface flex min-h-screen flex-col bg-[var(--env-ink)] text-[var(--env-cream)] antialiased">
      <MarketingHeader />
      {children}
      <MarketingFooter />
    </div>
  );
}
