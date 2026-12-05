/**
 * Client mirror of the API's Slugify (internal/service/workspace.go), used
 * only to preview the address a new workspace will get. The server derives
 * the real slug and may add a short suffix if the address is taken.
 */
const SLUG_BASE_MAX = 43;

export function slugify(name: string): string {
  let slug = "";
  let pendingHyphen = false;
  for (const ch of name.toLowerCase()) {
    if ((ch >= "a" && ch <= "z") || (ch >= "0" && ch <= "9")) {
      if (pendingHyphen && slug.length > 0) slug += "-";
      pendingHyphen = false;
      slug += ch;
    } else {
      pendingHyphen = true;
    }
  }
  if (slug.length > SLUG_BASE_MAX) slug = slug.slice(0, SLUG_BASE_MAX).replace(/-+$/, "");
  return slug.length < 2 ? "workspace" : slug;
}
