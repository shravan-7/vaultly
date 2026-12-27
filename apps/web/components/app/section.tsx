import { useId, type ReactNode } from "react";
import { Link } from "@/components/link";

/** One part of a page: a heading, what's in it, and where there's more. No box around it. */
export function Section({
  title,
  hint,
  aside,
  className = "",
  children,
}: {
  title: string;
  hint?: string;
  aside?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <section aria-labelledby={id} className={`min-w-0 ${className}`}>
      <div className="mb-3 flex min-h-11 flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div className="min-w-0">
          <h2 id={id}>{title}</h2>
          {hint && <p className="text-muted-foreground mt-0.5 text-sm">{hint}</p>}
        </div>
        {aside}
      </div>
      {children}
    </section>
  );
}

export function MoreLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <Link
      href={href}
      className="text-brand text-base font-semibold underline-offset-4 hover:underline"
    >
      {children}
    </Link>
  );
}

/** What a section says when it has nothing to list. */
export function Note({ children }: { children: ReactNode }) {
  return <p className="text-muted-foreground border-border border-t py-4 text-base">{children}</p>;
}

/** A section's list: a line over each row. */
export const rowList = "divide-border border-border divide-y border-t";

/** One line of it: what it is, how it stands, and what to do about it. */
export function ListRow({
  title,
  detail,
  status,
  actions,
}: {
  title: ReactNode;
  detail?: ReactNode;
  status?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <li className="flex flex-wrap items-center gap-x-5 gap-y-2.5 py-3.5">
      <div className="min-w-0 flex-1 basis-48">
        <p className="text-foreground text-base font-semibold break-words">{title}</p>
        {detail && <p className="text-muted-foreground text-sm break-words">{detail}</p>}
      </div>
      {status}
      {actions && <div className="flex gap-2">{actions}</div>}
    </li>
  );
}

const TONES = {
  quiet: "text-muted-foreground",
  warning: "text-warning",
  error: "text-error",
};

export function Status({
  tone = "quiet",
  children,
}: {
  tone?: keyof typeof TONES;
  children: ReactNode;
}) {
  return (
    <span className={`text-sm whitespace-nowrap tabular-nums ${TONES[tone]}`}>{children}</span>
  );
}

/** A row's buttons: the app's, one step smaller. */
export const compact = "h-10! px-3.5!";
