/**
 * Display formatting for API timestamps (ISO 8601 UTC), the way the reader's
 * browser writes dates. On the server, where nobody is known, American: no
 * page renders a date there that the browser would have to agree with.
 */
const locale = typeof navigator === "undefined" ? "en-US" : navigator.language || "en-US";

const dateFormat = new Intl.DateTimeFormat(locale, {
  year: "numeric",
  month: "short",
  day: "numeric",
});

const dateTimeFormat = new Intl.DateTimeFormat(locale, {
  year: "numeric",
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});

const shortDayFormat = new Intl.DateTimeFormat(locale, { month: "short", day: "numeric" });

const soonFormat = new Intl.DateTimeFormat(locale, {
  weekday: "short",
  day: "numeric",
  month: "short",
  hour: "2-digit",
  minute: "2-digit",
});

/** "Sat, Dec 5, 02:15 PM": a time close enough to need no year. */
export function formatSoon(at: Date): string {
  return soonFormat.format(at);
}

const dayFormat = new Intl.DateTimeFormat(locale, {
  weekday: "long",
  year: "numeric",
  month: "long",
  day: "numeric",
});

const timeFormat = new Intl.DateTimeFormat(locale, { hour: "2-digit", minute: "2-digit" });

/** "Saturday, December 5, 2026": a heading over that day's list. */
export function formatDay(iso: string): string {
  return dayFormat.format(new Date(iso));
}

/** "02:15 PM" */
export function formatTime(iso: string): string {
  return timeFormat.format(new Date(iso));
}

/** "Dec 5, 2026", as the reader writes it. */
export function formatDate(iso: string): string {
  return dateFormat.format(new Date(iso));
}

/** "Dec 5": a day near enough to need no year. */
export function formatShortDay(at: string | number | Date): string {
  return shortDayFormat.format(new Date(at));
}

/** "Dec 5, 2026, 02:15 PM" */
export function formatDateTime(iso: string): string {
  return dateTimeFormat.format(new Date(iso));
}

/** The local calendar date of an ISO timestamp, as yyyy-mm-dd (for <input type="date">). */
export function toDateInput(iso: string | null | undefined): string {
  if (!iso) return "";
  const d = new Date(iso);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** The end of a local calendar day (yyyy-mm-dd) as an ISO timestamp. */
export function endOfLocalDay(date: string): string {
  return new Date(`${date}T23:59:59`).toISOString();
}

/** Today's local date as yyyy-mm-dd. */
export function todayDateInput(): string {
  return toDateInput(new Date().toISOString());
}

/** "in 3 days", "today", "2 days ago": whole days between now and iso. */
export function relativeDays(iso: string): string {
  const days = Math.round((new Date(iso).getTime() - Date.now()) / 86_400_000);
  if (days === 0) return "today";
  if (days > 0) return `in ${days} ${days === 1 ? "day" : "days"}`;
  return `${-days} ${days === -1 ? "day" : "days"} ago`;
}

/**
 * How long ago, as people say it: "just now", "5 min ago", "3 hours ago",
 * "yesterday", "4 days ago", and the date once that says more.
 */
export function timeAgo(iso: string, now: number): string {
  const at = new Date(iso);
  const minutes = Math.floor((now - at.getTime()) / 60_000);
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes} min ago`;
  const today = new Date(now);
  const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const days = Math.round((midnight(today) - midnight(at)) / 86_400_000);
  if (days === 0) return `${count(Math.floor(minutes / 60), "hour")} ago`;
  if (days === 1) return "yesterday";
  return days < 7 ? `${days} days ago` : formatDate(iso);
}

/** "1 secret", "3 secrets". */
export const count = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;
