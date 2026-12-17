import { MarketingHeader, MarketingFooter } from "@/components/marketing";
import { getSourceUrl } from "@/lib/site-server";

/**
 * Marketing Layout - Public pages (homepage, features, security)
 *
 * @see apps/web/app/(marketing)/page.tsx - Homepage
 */
export default async function MarketingLayout({ children }: { children: React.ReactNode }) {
  const sourceUrl = await getSourceUrl();
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      <MarketingHeader />
      {children}
      <MarketingFooter sourceUrl={sourceUrl} />
    </div>
  );
}
