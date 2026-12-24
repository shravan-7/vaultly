/** The chart's top: a round number no bar passes, with a round half. */
export function axisTop(most: number): number {
  if (most <= 2) return 2;
  const size = 10 ** Math.floor(Math.log10(most));
  const step = [1, 2, 4, 6, 8, 10].find((s) => s * size >= most) ?? 10;
  const top = step * size;
  return top % 2 === 0 ? top : top + 1;
}

/** How a period's total compares with the one before it. */
export function changeSince(now: number, before: number): string {
  if (now === before) return "no change";
  const way = now > before ? "up" : "down";
  // A percentage of a handful says more than there is to say.
  if (before < 10) return `${way} from ${before}`;
  const percent = Math.round((Math.abs(now - before) / before) * 100);
  return percent === 0 ? "about the same" : `${way} ${percent.toLocaleString()}%`;
}
