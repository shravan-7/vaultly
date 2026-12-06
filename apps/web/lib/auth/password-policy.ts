import { z } from "zod";

/**
 * The password rule, shared by sign-up and password reset. Bounds stay in
 * lockstep with the API's DTOs (RegisterRequest and PasswordResetConfirmRequest:
 * min=12, max=128), so the form, the strength meter and the server agree.
 */
export const MIN_PASSWORD_LENGTH = 12;
export const MAX_PASSWORD_LENGTH = 128;

/** A new password: required and within the bounds. */
export const newPasswordSchema = z
  .string()
  .min(1, "Password is required")
  .min(MIN_PASSWORD_LENGTH, `Password must be at least ${MIN_PASSWORD_LENGTH} characters`)
  .max(MAX_PASSWORD_LENGTH, `Password must be at most ${MAX_PASSWORD_LENGTH} characters`);

export interface PasswordStrength {
  label: "weak" | "fair" | "good" | "strong";
  /** Segments of the four-part meter to fill. */
  met: 1 | 2 | 3 | 4;
}

/** A rough strength reading for the meter; null for an empty password. */
export function getPasswordStrength(pwd: string): PasswordStrength | null {
  if (!pwd) return null;
  const strength = [
    pwd.length >= MIN_PASSWORD_LENGTH,
    /[a-z]/.test(pwd),
    /[A-Z]/.test(pwd),
    /[0-9]/.test(pwd),
    /[^a-zA-Z0-9]/.test(pwd),
  ].filter(Boolean).length;

  if (strength <= 2) return { label: "weak", met: 1 };
  if (strength <= 3) return { label: "fair", met: 2 };
  if (strength <= 4) return { label: "good", met: 3 };
  return { label: "strong", met: 4 };
}
