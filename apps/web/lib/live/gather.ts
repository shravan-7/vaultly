/** What changes together is loaded together: at most once in this time. */
const MIN_GAP_MS = 3_000;
/** While changes keep coming, the loads get further apart, up to this. */
const MAX_GAP_MS = 30_000;

/**
 * Gathers topics and hands them to `load`: the first at once, the next after
 * a gap that doubles while changes keep coming and starts over once it has
 * been quiet. Loading a long list is many requests, and each user has only so
 * many a minute.
 */
export function gatherTopics(load: (topics: string[]) => void) {
  const topics = new Set<string>();
  let timer: ReturnType<typeof setTimeout> | undefined;
  let gap = MIN_GAP_MS;
  let loadedAt = -Infinity;

  const run = () => {
    timer = undefined;
    const now = Date.now();
    gap = now - loadedAt > 2 * gap ? MIN_GAP_MS : Math.min(2 * gap, MAX_GAP_MS);
    loadedAt = now;
    load([...topics]);
    topics.clear();
  };

  return {
    add(changed: string[]) {
      for (const topic of changed) topics.add(topic);
      // A little at random, or every open page would ask at once.
      timer ??= setTimeout(run, Math.max(loadedAt + gap - Date.now(), 0) + Math.random() * 300);
    },
    stop: () => clearTimeout(timer),
  };
}
