import { MarketingHeader, MarketingFooter } from "@/components/marketing";

/**
 * Marketing Layout - Public pages (homepage, features, security)
 *
 * @see apps/web/app/(marketing)/page.tsx - Homepage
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
