/**
 * Where a session's end takes this tab. More than one thing can end it at
 * once: an idle sign-out, and a request that finds the session gone. They
 * have to agree, or the later one wins and drops what the first had to say.
 */
let destination = "/signin";

/** Every way out of the session leads here from now on. */
export function endSessionAt(to: string): void {
  destination = to;
}

/** Load the sign-in page afresh, dropping everything this tab holds. */
export function goToSignIn(): void {
  if (typeof window === "undefined") return;
  // A full page load on purpose. This runs outside React, so there's no
  // router to push with.
  window.location.assign(destination);
}
