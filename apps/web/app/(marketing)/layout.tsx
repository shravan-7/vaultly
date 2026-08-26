import { MarketingHeader, MarketingFooter } from "@/components/marketing";

/**
 * Marketing Layout - Public pages (homepage, pricing)
 *
 * @see apps/web/app/(marketing)/page.tsx - Homepage
 * @see apps/web/app/(marketing)/pricing/page.tsx - Pricing
 */
export default function MarketingLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="env-surface bg-env-ink text-env-cream flex min-h-screen flex-col antialiased">
      <MarketingHeader />
      {children}
      <MarketingFooter />
    </div>
  );
}
