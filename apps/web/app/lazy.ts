import { lazyRouteComponent } from "@tanstack/react-router";

/** When the browser last began to leave the page. */
let leftAt = -Infinity;
window.addEventListener("beforeunload", () => {
  leftAt = performance.now();
});

/** How long leaving may take. The page is still here after it: the reader stayed. */
const LEAVING_MS = 10_000;

/**
 * Loads a page's code. When the page is left meanwhile, Firefox and Safari
 * cancel that, and it looks like a file that's gone. The router reloads for
 * those, which would cancel where the reader is going, so it hears of it only
 * if they're still here later.
 */
export async function unlessLeaving<T>(load: () => Promise<T>): Promise<T> {
  try {
    return await load();
  } catch (err) {
    const wait = leftAt + LEAVING_MS - performance.now();
    if (wait <= 0) throw err;
    await new Promise((resolve) => setTimeout(resolve, wait));
    return load();
  }
}

/** A component whose code is loaded when it's first needed. */
export const lazy: typeof lazyRouteComponent = (importer, exportName) =>
  lazyRouteComponent(() => unlessLeaving(importer), exportName);
