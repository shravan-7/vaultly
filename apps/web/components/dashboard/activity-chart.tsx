import { useState } from "react";
import { LoadError } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { axisTop, changeSince } from "@/lib/dashboard/activity";
import { useDashboardActivity } from "@/lib/dashboard/hooks";
import { formatShortDay } from "@/lib/format";
import type { ActivityCount, DashboardActivity } from "@/types";
import { Section } from "@/components/app/section";

const PERIODS = [7, 30, 90] as const;
interface Measure {
  key: keyof ActivityCount;
  label: string;
  /** "opened", as in "opened 3 times". */
  times: string;
}
const OPENED: Measure = { key: "opened", label: "Opened", times: "opened" };
const MEASURES: Measure[] = [
  OPENED,
  { key: "changed", label: "Added or changed", times: "added or changed" },
  { key: "shared", label: "Shared by link", times: "shared" },
];

/** "Dec 24", from the API's day. Read as local, or it's the day before. */
const shortDay = (date: string) => formatShortDay(`${date}T00:00:00`);
const times = (n: number) => (n === 1 ? "once" : `${n.toLocaleString()} times`);

/**
 * ActivityChart - how much secrets were opened, changed and shared, by day
 *
 * One measure at a time: they differ too much in size to share an axis. The
 * line above the bars reads out the day under the pointer, and the busiest
 * otherwise; the same numbers are in a table for a screen reader.
 */
export function ActivityChart({ className }: { className?: string }) {
  const [period, setPeriod] = useState<(typeof PERIODS)[number]>(30);
  const [measure, setMeasure] = useState(OPENED);
  const { data, isLoadingError, isPlaceholderData, refetch } = useDashboardActivity(period);

  return (
    <Section
      title="Activity"
      aside={
        <div
          role="group"
          aria-label="Period"
          className="border-border flex gap-0.5 rounded-lg border p-0.5"
        >
          {PERIODS.map((days) => (
            <button
              key={days}
              type="button"
              aria-pressed={days === period}
              onClick={() => setPeriod(days)}
              className={`h-9 rounded-sm px-3 text-sm font-semibold transition-colors ${
                days === period
                  ? "bg-brand-wash text-brand"
                  : "text-muted-foreground hover:bg-muted"
              }`}
            >
              {days} days
            </button>
          ))}
        </div>
      }
      {...(className ? { className } : {})}
    >
      {isLoadingError ? (
        <LoadError what="the activity" onRetry={() => void refetch()} />
      ) : !data ? (
        <Loading className="bg-muted h-72 rounded-lg" />
      ) : (
        <div className={isPlaceholderData ? "opacity-60 transition-opacity" : "transition-opacity"}>
          <div role="group" aria-label="What to show" className="grid grid-cols-3 gap-2.5">
            {MEASURES.map((m) => {
              const total = data.days.reduce((sum, d) => sum + d[m.key], 0);
              const on = m.key === measure.key;
              return (
                <button
                  key={m.key}
                  type="button"
                  aria-pressed={on}
                  onClick={() => setMeasure(m)}
                  className={`min-w-0 rounded-lg border px-3.5 py-3 text-left transition-colors ${
                    on ? "border-brand-line bg-brand-wash" : "border-border hover:bg-muted"
                  }`}
                >
                  <span className="text-muted-foreground block text-sm">{m.label}</span>
                  <span className="text-foreground mt-0.5 block text-2xl font-semibold tracking-tight tabular-nums">
                    {total.toLocaleString()}
                  </span>
                  <span className="text-muted-foreground mt-0.5 block text-sm">
                    {changeSince(total, data.previous[m.key])}
                  </span>
                </button>
              );
            })}
          </div>
          <Bars days={data.days} measure={measure} />
        </div>
      )}
    </Section>
  );
}

function Bars({ days, measure }: { days: DashboardActivity["days"]; measure: Measure }) {
  const [over, setOver] = useState<string | null>(null);
  const values = days.map((d) => ({ date: d.date, n: d[measure.key] }));
  const most = values.reduce((a, b) => (b.n > a.n ? b : a), { date: "", n: 0 });
  const top = axisTop(most.n);
  const shown = values.find((v) => v.date === over);
  const first = values[0];
  const middle = values[Math.floor(values.length / 2)];

  return (
    <>
      <p className="text-muted-foreground mt-5 mb-4 text-base">
        {shown
          ? `${shortDay(shown.date)}: ${shown.n === 0 ? `nothing ${measure.times}` : `${measure.times} ${times(shown.n)}`}`
          : most.n === 0
            ? `Nothing was ${measure.times} in these ${days.length} days.`
            : `Busiest day, ${shortDay(most.date)}: ${measure.times} ${times(most.n)}`}
      </p>
      <div aria-hidden="true" className="flex gap-2.5">
        <div className="text-faint -my-2 flex h-43 flex-col justify-between text-right text-xs tabular-nums">
          <span>{top.toLocaleString()}</span>
          <span>{(top / 2).toLocaleString()}</span>
          <span>0</span>
        </div>
        <div className="min-w-0 flex-1">
          <div
            className="border-border relative flex h-39 border-b"
            onPointerLeave={() => setOver(null)}
          >
            <span className="border-border-subtle absolute inset-x-0 top-0 border-t" />
            <span className="border-border-subtle absolute inset-x-0 top-1/2 border-t" />
            {values.map((v) => (
              <div
                key={v.date}
                data-day={v.date}
                onPointerEnter={() => setOver(v.date)}
                className={`relative flex min-w-0 flex-1 items-end justify-center ${
                  days.length > 30 ? "px-[0.5px]" : "px-px"
                }`}
              >
                <div
                  className={`bg-bar w-full max-w-7 transition-opacity ${
                    days.length > 30 ? "rounded-t-xs" : "rounded-t-[4px]"
                  } ${v.date === (shown ?? most).date ? "" : "opacity-55"}`}
                  // A day with little is still a day with something.
                  style={{ height: v.n === 0 ? 0 : `max(2px, ${(v.n / top) * 100}%)` }}
                />
              </div>
            ))}
          </div>
          <div className="text-faint mt-1.5 flex justify-between text-xs">
            <span>{first && shortDay(first.date)}</span>
            <span>{middle && shortDay(middle.date)}</span>
            <span>Today</span>
          </div>
        </div>
      </div>
      {/* Hidden by a box around it: a table is always as tall as its rows, and
          would lengthen the page. */}
      <div className="sr-only">
        <table>
          <caption>{`${measure.label}, by day`}</caption>
          <thead>
            <tr>
              <th scope="col">Day</th>
              <th scope="col">Times</th>
            </tr>
          </thead>
          <tbody>
            {values.map((v) => (
              <tr key={v.date}>
                <th scope="row">{shortDay(v.date)}</th>
                <td>{v.n}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
