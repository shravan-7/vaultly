"use client";

import { useResendVerification } from "@/lib/account/hooks";

/**
 * ResendVerification - the one action an unverified address needs
 *
 * Shows the API's one-a-minute pace as a countdown rather than failing,
 * and says plainly when an email went out. `className` styles the button so
 * the banner and the profile page can each use their own register.
 */
export function ResendVerification({ className }: { className: string }) {
  const { resend, sending, sent, secondsLeft, error } = useResendVerification();
  const waiting = secondsLeft > 0;

  return (
    <span className="inline-flex flex-wrap items-center gap-3">
      <button type="button" onClick={resend} disabled={sending || waiting} className={className}>
        {sending ? "Sending…" : waiting ? `Resend in ${secondsLeft}s` : "Resend email"}
      </button>
      <span role="status" aria-live="polite" className="text-muted-foreground text-[12.5px]">
        {error ?? (sent ? "Sent. Check your inbox." : "")}
      </span>
    </span>
  );
}
