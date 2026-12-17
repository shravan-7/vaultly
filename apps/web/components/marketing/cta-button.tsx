import Link from "next/link";

/**
 * PrimaryCta - the page's one loud action, in the pastel sage fill
 *
 * Hover brightens the fill; the arrow drifts a pixel. No scale, no glow —
 * pressed, not lit.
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
      className={`bg-sage-fill text-sage-ink hover:bg-sage-fill-hover group inline-flex h-12 items-center justify-center gap-3 rounded-lg px-6 text-[15px] font-medium whitespace-nowrap transition-colors sm:h-14 sm:px-8 ${className}`}
    >
      {children}
      <span aria-hidden="true" className="transition-transform group-hover:translate-x-0.5">
        →
      </span>
    </Link>
  );
}
