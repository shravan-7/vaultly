import { connection } from "next/server";
import { resolveSourceUrl, resolveWebUrl } from "@/lib/site";

/**
 * The source URL for this instance, from SOURCE_URL at request time (not
 * build time), so the published image serves any operator's fork.
 */
export async function getSourceUrl(): Promise<string> {
  await connection();
  return resolveSourceUrl(process.env.SOURCE_URL);
}

/**
 * This instance's public origin, from APP_WEB_URL at request time (the same
 * variable the API uses for links in emails), so the published image serves
 * any domain.
 */
export async function getWebUrl(): Promise<string> {
  await connection();
  return resolveWebUrl(process.env.APP_WEB_URL);
}
