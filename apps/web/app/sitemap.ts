import type { MetadataRoute } from "next";
import { getWebUrl } from "@/lib/site-server";

/**
 * Sitemap - the public surface inventory
 *
 * Only marketing routes are listed; everything behind auth is
 * user-specific and the share pages are token-addressed.
 *
 * The origin is the instance's own (APP_WEB_URL), read per request so the
 * published image serves any domain.
 *
 * @see apps/web/app/robots.ts - Crawl directives
 */
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const base = await getWebUrl();
  const routes = ["/", "/features", "/security"];

  return routes.map((route) => ({
    url: `${base}${route}`,
    lastModified: new Date(),
    changeFrequency: "monthly",
    priority: route === "/" ? 1 : 0.7,
  }));
}
