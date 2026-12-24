const TONES = {
  quiet: "bg-muted text-muted-foreground",
  sage: "bg-sage-wash text-sage",
  lav: "bg-lav-wash text-lav",
  warning: "bg-warning-wash text-warning",
  error: "bg-error-wash text-error",
};

/** A small word beside a name: what it is, or how it stands. */
export function Mark({
  tone = "quiet",
  label,
  children,
}: {
  tone?: keyof typeof TONES;
  /** Said in full, for a short form such as "2FA". */
  label?: string;
  children: React.ReactNode;
}) {
  return (
    <span
      title={label}
      role={label ? "img" : undefined}
      aria-label={label}
      className={`inline-flex h-5 shrink-0 items-center rounded-md px-1.5 text-[12px] leading-none font-medium ${TONES[tone]}`}
    >
      {children}
    </span>
  );
}
