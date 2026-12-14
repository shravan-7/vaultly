import type { MetadataRoute } from "next";
import { getWebUrl } from "@/lib/site-server";

/**
 * Robots - crawl directives
 *
 * Marketing is crawlable; authenticated and share surfaces are not.
 * Share links are bearer tokens — they must never reach an index.
 *
 * @see apps/web/app/sitemap.ts - Public URL inventory
 */
export default async function robots(): Promise<MetadataRoute.Robots> {
  const base = await getWebUrl();
  return {
    rules: [
      {
        userAgent: "*",
        allow: "/",
        disallow: ["/dashboard", "/vaults", "/settings", "/share/", "/api/"],
      },
    ],
    sitemap: `${base}/sitemap.xml`,
  };
}
