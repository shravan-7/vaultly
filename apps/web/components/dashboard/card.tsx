import { useId, type ReactNode } from "react";
import Link from "next/link";

/** One panel of the dashboard: a title, what's in it, and where there's more. */
export function Card({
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
    <section
      aria-labelledby={id}
      className={`border-border bg-card min-w-0 rounded-xl border px-5 py-4.5 ${className}`}
    >
      <div className="mb-2 flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div>
          <h2
            id={id}
            className="text-foreground text-[15px] leading-snug font-semibold tracking-normal"
          >
            {title}
          </h2>
          {hint && <p className="text-muted-foreground mt-0.5 text-[13px]">{hint}</p>}
        </div>
        {aside}
      </div>
      {children}
    </section>
  );
}

export function CardLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <Link
      href={href}
      className="text-sage text-[13px] font-medium underline underline-offset-4 hover:no-underline"
    >
      {children}
    </Link>
  );
}

/** What a card says when it has nothing to list. */
export function CardNote({ children }: { children: ReactNode }) {
  return <p className="text-muted-foreground py-3 text-[14px] leading-relaxed">{children}</p>;
}

/** One line of a card's list: what it is, how it stands, and what to do about it. */
export function CardRow({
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
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 py-3">
      <div className="min-w-0 flex-1 basis-40">
        <p className="text-foreground truncate text-[14px] leading-snug font-medium">{title}</p>
        {detail && <p className="text-muted-foreground mt-0.5 text-[13px] break-words">{detail}</p>}
      </div>
      {status}
      {actions && <div className="flex gap-2">{actions}</div>}
    </li>
  );
}

const TONES = {
  quiet: "text-faint",
  warning: "text-warning",
  error: "text-error",
  lav: "text-lav",
};

export function Status({
  tone = "quiet",
  children,
}: {
  tone?: keyof typeof TONES;
  children: ReactNode;
}) {
  return (
    <span className={`font-mono text-[13px] whitespace-nowrap tabular-nums ${TONES[tone]}`}>
      {children}
    </span>
  );
}

export const cardList = "divide-border-subtle divide-y";

/** A row's buttons: the app's, one step smaller. */
export const compact = "h-9! px-3!";
