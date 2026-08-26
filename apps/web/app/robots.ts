import type { MetadataRoute } from "next";

/**
 * Robots - crawl directives
 *
 * Marketing is crawlable; authenticated and share surfaces are not.
 * Share links are bearer tokens — they must never reach an index.
 *
 * @see apps/web/app/sitemap.ts - Public URL inventory
 */
export default function robots(): MetadataRoute.Robots {
  return {
    rules: [
      {
        userAgent: "*",
        allow: "/",
        disallow: ["/dashboard", "/vaults", "/settings", "/share/", "/api/"],
      },
    ],
    sitemap: `${process.env.NEXT_PUBLIC_WEB_URL ?? "https://vaultly.dev"}/sitemap.xml`,
  };
}
