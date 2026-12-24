/**
 * A cron schedule in words, for the ones people set: "every day at 02:00
 * UTC". The worker reads them in UTC. Anything else stays as written.
 */
export function scheduleText(spec: string): string {
  const [minute = "", hour = "", ...rest] = spec.trim().split(/\s+/);
  if (rest.length !== 3 || rest.some((part) => part !== "*")) return spec;
  const at = (n: string) => n.padStart(2, "0");
  const step = /^\*\/(\d+)$/.exec(minute)?.[1];
  if (hour === "*") {
    if (minute === "*") return "every minute";
    if (step) return `every ${step} minutes`;
    if (/^\d+$/.test(minute)) return minute === "0" ? "every hour" : `every hour at :${at(minute)}`;
  }
  return /^\d+$/.test(minute) && /^\d+$/.test(hour)
    ? `every day at ${at(hour)}:${at(minute)} UTC`
    : spec;
}
