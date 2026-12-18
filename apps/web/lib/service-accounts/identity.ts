/**
 * A service account's address is under a reserved domain nobody receives
 * mail at (Slice 8.1, API ADR-065). Grant lists show "service account"
 * instead of it.
 */
export const SERVICE_ACCOUNT_EMAIL_DOMAIN = "service-accounts.vaultly.invalid";

export function isServiceAccountEmail(email: string): boolean {
  return email.trim().toLowerCase().endsWith(`@${SERVICE_ACCOUNT_EMAIL_DOMAIN}`);
}

/** What to show for someone's address: theirs, or "service account". */
export function shownEmail(email: string): string {
  return isServiceAccountEmail(email) ? "service account" : email;
}
