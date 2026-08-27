import Link from "next/link";

/**
 * SealButton - The primary CTA, as the round evidence seal
 *
 * The system's one round object (Cut Corner Rule, DESIGN.md). Hover
 * brightens by scale only — seals are pressed, not lit.
 */
export function SealButton({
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
      className={`env-seal group inline-flex h-14 items-center justify-center gap-3 px-9 text-[15px] font-semibold tracking-wide whitespace-nowrap transition-transform hover:scale-[1.02] active:scale-[0.99] ${className}`}
    >
      {children}
      <span
        aria-hidden
        className="font-mono text-xs opacity-70 transition-transform group-hover:translate-x-1"
      >
        →
      </span>
    </Link>
  );
}
