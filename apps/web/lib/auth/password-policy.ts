import { z } from "@/lib/zod";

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
  label: "too short" | "weak" | "fair" | "good" | "strong";
  /** Segments of the four-part meter to fill. */
  met: 0 | 1 | 2 | 3 | 4;
  /** The five criteria, in display order, with their met state. */
  criteria: Array<{ hint: string; met: boolean }>;
}

/**
 * A rough strength reading for the meter; null for an empty password.
 * Length is the first-class criterion: a password under the minimum the
 * form itself enforces can never read as "good" — the meter and the
 * validator must not disagree in front of the user.
 */
export function getPasswordStrength(pwd: string): PasswordStrength | null {
  if (!pwd) return null;
  const criteria = [
    {
      hint: `${MIN_PASSWORD_LENGTH}+ characters`,
      met: pwd.length >= MIN_PASSWORD_LENGTH,
    },
    { hint: "lowercase", met: /[a-z]/.test(pwd) },
    { hint: "uppercase", met: /[A-Z]/.test(pwd) },
    { hint: "a number", met: /[0-9]/.test(pwd) },
    { hint: "a symbol", met: /[^a-zA-Z0-9]/.test(pwd) },
  ];
  const met = criteria.filter((c) => c.met).length;
  const longEnough = pwd.length >= MIN_PASSWORD_LENGTH;

  if (met === 0) return { label: "too short", met: 0, criteria };
  if (!longEnough) return { label: "too short", met: 1, criteria };
  if (met <= 2) return { label: "weak", met: 1, criteria };
  if (met <= 3) return { label: "fair", met: 2, criteria };
  if (met <= 4) return { label: "good", met: 3, criteria };
  return { label: "strong", met: 4, criteria };
}
