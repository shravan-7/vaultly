import { Link } from "@/components/link";
import { LoadError } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { useNow } from "@/lib/access/expiry";
import { useDashboardUpcoming } from "@/lib/dashboard/hooks";
import { LABEL_MAX, TIMELINE_DAYS, placeOnLines } from "@/lib/dashboard/timeline";
import { formatShortDay, relativeDays } from "@/lib/format";
import type { DashboardUpcoming, UpcomingEvent } from "@/types";
import { Section, Note, ListRow, Status, rowList } from "@/components/app/section";

const DAY = 86_400_000;
/** Inside this, a dot is amber: about as long as the expiry warnings. */
const SOON = 7 * DAY;
const LINE_PX = 30;
/** How many the list has, where the timeline doesn't fit. */
const LISTED = 8;

const LANES: {
  kind: UpcomingEvent["kind"];
  name: string;
  total: keyof DashboardUpcoming["totals"];
}[] = [
  { kind: "expires", name: "Expires", total: "expires" },
  { kind: "change", name: "Should change", total: "change" },
  { kind: "access_ends", name: "Access ends", total: "accessEnds" },
];

const isSoon = (at: string, now: number) => new Date(at).getTime() - now < SOON;
const hrefOf = (e: UpcomingEvent) =>
  e.kind === "access_ends" ? `/vaults/${e.vaultId}` : `/vaults/${e.vaultId}/secrets/${e.subjectId}`;

/**
 * Upcoming - what the next 30 days bring, on a line each for what expires,
 * what should change, and whose access ends
 *
 * What is late already is under "Needs you". The timeline needs a wide
 * screen; a narrower one gets the same as a list.
 */
export function Upcoming({ everyone, className }: { everyone?: boolean; className?: string }) {
  const { data, isLoadingError, refetch } = useDashboardUpcoming();
  const now = useNow();
  // One's own access needs no name on it.
  const textOf = (e: UpcomingEvent) =>
    e.kind !== "access_ends" ? e.label : everyone ? `${e.label}, ${e.vaultName}` : e.vaultName;

  return (
    <Section title="Next 30 days" {...(className ? { className } : {})}>
      {isLoadingError ? (
        <LoadError what="what's coming up" onRetry={() => void refetch()} />
      ) : !data ? (
        <Loading className="bg-muted h-40 rounded-lg" />
      ) : data.events.length === 0 ? (
        <Note>
          Nothing expires, no secret is due to change, and no access ends in the next 30 days.
        </Note>
      ) : (
        <>
          <Timeline data={data} textOf={textOf} now={now} />
          <Agenda data={data} textOf={textOf} now={now} />
        </>
      )}
    </Section>
  );
}

interface Parts {
  data: DashboardUpcoming;
  textOf: (event: UpcomingEvent) => string;
  now: number;
}

function Timeline({ data, textOf, now }: Parts) {
  return (
    <div className="hidden xl:block">
      <div className="divide-border border-border divide-y border-t">
        {LANES.filter((lane) => data.totals[lane.total] > 0).map((lane) => {
          const events = data.events.filter((e) => e.kind === lane.kind);
          const { placed, lines } = placeOnLines(events, textOf, now);
          const more = data.totals[lane.total] - placed.length;
          return (
            <div key={lane.kind} className="flex items-center py-2.5">
              <div className="text-muted-foreground w-28 flex-none text-sm">
                {lane.name}
                {more > 0 && <span className="text-faint block">{more} more</span>}
              </div>
              <ul
                aria-label={lane.name}
                className="relative min-w-0 flex-1"
                style={{ height: lines * LINE_PX }}
              >
                {placed.map((p) => (
                  <li
                    key={`${p.event.subjectId}${p.event.vaultId}`}
                    className="absolute"
                    style={{
                      top: p.line * LINE_PX,
                      height: LINE_PX,
                      ...(p.before ? { right: `${100 - p.at}%` } : { left: `${p.at}%` }),
                    }}
                  >
                    <Link
                      href={hrefOf(p.event)}
                      title={`${p.text}, ${formatShortDay(p.event.at)}`}
                      className={`text-foreground flex h-full items-center gap-2 text-sm whitespace-nowrap underline-offset-4 hover:underline ${
                        p.before ? "flex-row-reverse" : ""
                      }`}
                    >
                      <Dot soon={isSoon(p.event.at, now)} />
                      <span className="truncate" style={{ maxWidth: LABEL_MAX }}>
                        {p.text}
                      </span>
                      <span className="sr-only">, {formatShortDay(p.event.at)}</span>
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          );
        })}
      </div>
      <div aria-hidden="true" className="border-border relative ml-28 h-5 border-t">
        {[0, 7, 14, 21, 28].map((d) => (
          <span
            key={d}
            className="text-faint absolute top-1.5 text-xs whitespace-nowrap"
            style={{ left: `${(d / TIMELINE_DAYS) * 100}%` }}
          >
            {d === 0 ? "Today" : formatShortDay(now + d * DAY)}
          </span>
        ))}
      </div>
    </div>
  );
}

function Agenda({ data, textOf, now }: Parts) {
  const shown = data.events.slice(0, LISTED);
  const more = data.totals.expires + data.totals.change + data.totals.accessEnds - shown.length;
  return (
    <div className="xl:hidden">
      <ul className={rowList}>
        {shown.map((e) => (
          <ListRow
            key={`${e.kind}${e.subjectId}${e.vaultId}`}
            title={<Link href={hrefOf(e)}>{textOf(e)}</Link>}
            detail={`${LANES.find((l) => l.kind === e.kind)?.name} ${relativeDays(e.at)}`}
            status={
              <Status tone={isSoon(e.at, now) ? "warning" : "quiet"}>{formatShortDay(e.at)}</Status>
            }
          />
        ))}
      </ul>
      {more > 0 && <p className="text-muted-foreground pt-2 text-sm">and {more} more</p>}
    </div>
  );
}

function Dot({ soon }: { soon: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`h-2.5 w-2.5 flex-none rounded-full ${soon ? "bg-warning" : "bg-bar"}`}
    />
  );
}
