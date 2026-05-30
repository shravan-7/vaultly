import { MarketingHeader, MarketingFooter } from "@/components/marketing";
/**
 * Marketing Layout - Public pages (homepage, pricing)
 *
 * This layout wraps public-facing pages with marketing navigation and footer.
 * Uses Server Components for optimal SEO and zero client JS.
 *
 * @see apps/web/app/(marketing)/page.tsx - Homepage
 * @see apps/web/app/(marketing)/pricing/page.tsx - Pricing comparison
 */
export default function MarketingLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      <MarketingHeader />
      {children}
      <MarketingFooter />
    </div>
  );
}
