import type { MetadataRoute } from "next";

/**
 * Sitemap - the public surface inventory
 *
 * Only marketing routes are listed; everything behind auth is
 * user-specific and the share pages are token-addressed.
 *
 * @see apps/web/app/robots.ts - Crawl directives
 */
export default function sitemap(): MetadataRoute.Sitemap {
  const base = process.env.NEXT_PUBLIC_WEB_URL ?? "https://vaultly.dev";
  const routes = ["/", "/features", "/security", "/pricing", "/contact", "/privacy", "/terms"];

  return routes.map((route) => ({
    url: `${base}${route}`,
    lastModified: new Date(),
    changeFrequency: "monthly",
    priority: route === "/" ? 1 : 0.7,
  }));
}
