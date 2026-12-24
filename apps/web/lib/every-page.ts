import type { PageMeta } from "@/types";

/** Collects a paged list whole, for a picker that has to offer everything. */
export async function everyPage<T>(
  load: (page: number) => Promise<{ items: T[]; meta: PageMeta }>,
): Promise<T[]> {
  const all: T[] = [];
  for (let page = 1; ; page++) {
    const { items, meta } = await load(page);
    all.push(...items);
    // An empty page ends it too: the list may have shrunk meanwhile.
    if (items.length === 0 || meta.page * meta.perPage >= meta.total) return all;
  }
}
