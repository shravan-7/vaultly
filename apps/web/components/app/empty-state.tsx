import type { LucideIcon } from "lucide-react";

/**
 * EmptyState - a quiet panel with nothing in it yet
 *
 * A small inline mark beside the title, one honest sentence about why
 * it's empty, and the action that fills it.
 */

interface EmptyStateProps {
  icon: LucideIcon;
  title: string;
  description: string;
  action?: React.ReactNode;
  /** 1 when it stands for the whole page. */
  headingLevel?: 1 | 2;
}

export function EmptyState({
  icon: Icon,
  title,
  description,
  action,
  headingLevel = 2,
}: EmptyStateProps) {
  const Heading = headingLevel === 1 ? "h1" : "h2";
  return (
    <div className="border-border bg-card flex flex-col items-center rounded-xl border px-6 py-14 text-center">
      <Heading className="text-foreground flex items-center gap-2.5 text-[17px] font-semibold tracking-[-0.01em]">
        <Icon size={17} strokeWidth={1.75} aria-hidden="true" className="text-faint" />
        {title}
      </Heading>
      <p className="text-muted-foreground mt-2 max-w-[44ch] text-[14px] leading-relaxed">
        {description}
      </p>
      {action && <div className="mt-6">{action}</div>}
    </div>
  );
}
