import { z } from "zod";

/**
 * User entity representing an authenticated user.
 */
export interface User {
  id: string;
  email: string;
  fullName: string;
  emailVerified: boolean;
}

/**
 * Zod schema for User validation (useful for form validation and API response parsing).
 */
export const userSchema = z.object({
  id: z.string(),
  email: z.email(),
  fullName: z.string(),
  emailVerified: z.boolean(),
});
