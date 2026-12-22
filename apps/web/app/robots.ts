import type { MetadataRoute } from "next";

/** An instance is someone's private vault: crawlers have no business in it. */
export default function robots(): MetadataRoute.Robots {
  return { rules: [{ userAgent: "*", disallow: "/" }] };
}
