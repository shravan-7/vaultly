/** What someone typed in an IP list: one range a line, or separated by commas or spaces. */
export function parseRanges(text: string): string[] {
  return text.split(/[\s,]+/).filter(Boolean);
}

/** The text with ip on a line of its own, unless it's there. */
export function addRange(text: string, ip: string): string {
  const ranges = parseRanges(text);
  return (ranges.includes(ip) ? ranges : [...ranges, ip]).join("\n");
}
