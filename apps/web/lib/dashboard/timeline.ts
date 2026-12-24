import type { UpcomingEvent } from "@/types";

/** The days the timeline covers, and the pixels it has for them at least. */
export const TIMELINE_DAYS = 30;
const TRACK = 800;
/** A label's room: its dot and gaps, about 7px a letter, and never more than
 * this, where it's cut short. */
export const LABEL_MAX = 180;
const labelWidth = (text: string) => Math.min(LABEL_MAX, text.length * 7) + 30;
/** The lines one kind may take. */
const LINES = 3;

export interface Placed {
  event: UpcomingEvent;
  /** What it says beside its dot. */
  text: string;
  /** How far along, 0 to 100. */
  at: number;
  /** Too near the end to have its label after it. */
  before: boolean;
  line: number;
}

/**
 * Puts one kind's events on as few lines as it can without a label over
 * another; what has no room on the last line is left out and counted.
 */
export function placeOnLines(
  events: UpcomingEvent[],
  textOf: (event: UpcomingEvent) => string,
  now: number,
): { placed: Placed[]; lines: number; left: number } {
  const taken: [number, number][][] = [];
  const placed: Placed[] = [];
  for (const event of events) {
    const text = textOf(event);
    const days = (new Date(event.at).getTime() - now) / 86_400_000;
    const at = (Math.min(Math.max(days, 0), TIMELINE_DAYS) / TIMELINE_DAYS) * 100;
    const x = (at / 100) * TRACK;
    const before = x + labelWidth(text) > TRACK;
    const [from, to] = before ? [x - labelWidth(text), x + 14] : [x - 4, x + labelWidth(text)];
    let line = taken.findIndex((spans) => spans.every(([a, b]) => to <= a || from >= b));
    if (line === -1) {
      if (taken.length === LINES) continue;
      line = taken.push([]) - 1;
    }
    taken[line]?.push([from, to]);
    placed.push({ event, text, at, before, line });
  }
  return { placed, lines: Math.max(taken.length, 1), left: events.length - placed.length };
}
