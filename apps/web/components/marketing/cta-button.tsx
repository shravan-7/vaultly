import Link from "next/link";

/**
 * PrimaryCta - the page's one loud action, in the pastel sage fill
 *
 * Hover brightens the fill and nothing else moves — color-only, per the
 * design's motion budget.
 */
export function PrimaryCta({
  href,
  children,
  className = "",
}: {
  href: string;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <Link
      href={href}
      className={`bg-sage-pill text-sage-pill-foreground hover:bg-sage-pill-hover group inline-flex h-12 items-center justify-center gap-3 rounded-lg px-6 text-[15px] font-medium whitespace-nowrap transition-colors sm:h-14 sm:px-8 ${className}`}
    >
      {children}
      <span aria-hidden="true">→</span>
    </Link>
  );
}
