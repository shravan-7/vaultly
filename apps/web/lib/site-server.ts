import { connection } from "next/server";
import { resolveSourceUrl } from "@/lib/site";

/**
 * The source URL for this instance, from SOURCE_URL at request time (not
 * build time), so the published image serves any operator's fork.
 */
export async function getSourceUrl(): Promise<string> {
  await connection();
  return resolveSourceUrl(process.env.SOURCE_URL);
}
