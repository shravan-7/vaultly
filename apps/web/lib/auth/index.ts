/**
 * Web Session module — the single owner of the logged-in user's session.
 *
 * Public surface: {@link useSession} (read state + invoke actions) and
 * {@link SessionProvider} (wires interceptors on the shared apiClient).
 * Everything else — the store, token decode, the refresh strategy,
 * single-flight, and the interceptors — is an internal detail.
 */
export {
  SessionProvider,
  adoptSession,
  completeGoogleSignIn,
  forgetLocalSession,
  useSession,
} from "./session";
export type { LoginOutcome } from "./session";
