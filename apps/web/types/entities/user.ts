import { z } from "zod";

/**
 * User entity representing an authenticated user.
 */
export interface User {
  id: string;
  email: string;
  fullName: string;
  emailVerified: boolean;
  /** A second factor is on; owners and admins need one (Slice 4.5). */
  twoFactorEnabled?: boolean;
  /** False for an account made with Google until it sets one (Slice 4.6). */
  hasPassword?: boolean;
  /** A sign-in from a browser the account hasn't used is emailed (Slice 7.3). */
  notifyNewSignIn?: boolean;
  /** Manages this instance's accounts in the admin area (Slice 9.3). */
  isInstanceAdmin?: boolean;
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
