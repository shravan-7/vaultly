import type { PageMeta } from "@/types";

/** The number of the page after this one; undefined after the last. */
export const nextPage = (meta: PageMeta): number | undefined =>
  meta.page * meta.perPage < meta.total ? meta.page + 1 : undefined;

/** Collects a paged list whole, for a picker that has to offer everything. */
export async function everyPage<T>(
  load: (page: number) => Promise<{ items: T[]; meta: PageMeta }>,
): Promise<T[]> {
  const all: T[] = [];
  for (let page = 1; ; page++) {
    const { items, meta } = await load(page);
    all.push(...items);
    // An empty page ends it too: the list may have shrunk meanwhile.
    if (items.length === 0 || nextPage(meta) === undefined) return all;
  }
}
