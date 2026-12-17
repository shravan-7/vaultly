import { MarketingHeader, MarketingFooter } from "@/components/marketing";
import { SessionBootstrap } from "@/components/auth/session-bootstrap";
import { getSourceUrl } from "@/lib/site-server";

/**
 * Marketing Layout - Public pages (homepage, features, security)
 *
 * SessionBootstrap spends the shared refresh cookie so the header can
 * drop its sign-in actions for someone who is already in (the tab's
 * client session lives in sessionStorage, which a fresh tab starts
 * without).
 *
 * @see apps/web/app/(marketing)/page.tsx - Homepage
 */
export default async function MarketingLayout({ children }: { children: React.ReactNode }) {
  const sourceUrl = await getSourceUrl();
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      <SessionBootstrap quiet />
      <MarketingHeader />
      {children}
      <MarketingFooter sourceUrl={sourceUrl} />
    </div>
  );
}
