import type { LucideIcon } from "lucide-react";

/**
 * EmptyState - a sealed panel with nothing in it yet
 *
 * Hatch over ink (the sealed material), one honest sentence about why it's
 * empty, and the action that fills it.
 */

interface EmptyStateProps {
  icon: LucideIcon;
  title: string;
  description: string;
  action?: React.ReactNode;
}

export function EmptyState({ icon: Icon, title, description, action }: EmptyStateProps) {
  return (
    <div className="env-hatch border-env-line flex flex-col items-center rounded-sm border px-6 py-14 text-center">
      <span
        aria-hidden="true"
        className="border-env-line bg-env-ink text-env-cream-mid flex size-11 items-center justify-center rounded-sm border"
      >
        <Icon size={19} strokeWidth={1.75} />
      </span>
      <h2 className="text-env-cream mt-5 text-[17px] font-semibold tracking-[-0.01em]">{title}</h2>
      <p className="text-env-cream-mid mt-2 max-w-[44ch] text-[14px] leading-relaxed">
        {description}
      </p>
      {action && <div className="mt-6">{action}</div>}
    </div>
  );
}
