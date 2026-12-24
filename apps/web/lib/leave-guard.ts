/**
 * The page's say before it's left (see hooks/use-leave-guard.ts). Links and
 * the browser's own buttons are caught there; code that navigates by itself
 * (the command palette, the bell, the workspace switcher) asks here first.
 */
type Guard = (proceed: () => void) => void;

let guard: Guard | null = null;
let unasked = false;

export function setLeaveGuard(next: Guard | null): void {
  guard = next;
}

/** Runs `proceed`, now or once the page's reader agrees to lose their changes. */
export function confirmLeave(proceed: () => void): void {
  if (guard) guard(proceed);
  else proceed();
}

/** The page is about to go whatever is unsaved on it: the browser won't ask. */
export function leaveUnasked(): void {
  unasked = true;
}

export function leavingUnasked(): boolean {
  return unasked;
}
