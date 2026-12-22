import type {
  AxiosError,
  AxiosInstance,
  AxiosRequestConfig,
  InternalAxiosRequestConfig,
} from "axios";

/**
 * Re-verification for sensitive actions (Slice 4.4, API ADR-051).
 *
 * Deleting a workspace, handing it over and the CSV exports answer 403
 * `reverification_required` unless this session confirmed it's the account's
 * owner in the last ten minutes. The interceptor below catches that, asks
 * once (a shared dialog registered with setReverifyPrompter: the password,
 * or a code when two-factor is on), and retries the request. Requests that
 * already carry the password (reverifyWith) use it instead of asking.
 */

export const REVERIFY_PATH = "/auth/reverify";

// String keys, not Symbols: axios copies only string keys into a retried
// config (see interceptors.ts).
const REVERIFIED = "_vaultlyReverified";
const PASSWORD = "_vaultlyReverifyPassword";

type ReverifyConfig = InternalAxiosRequestConfig & {
  [REVERIFIED]?: boolean;
  [PASSWORD]?: string;
};

/**
 * Request config for a form that already asked for the password: if the
 * session needs re-verifying, it's used instead of a second prompt.
 */
export function reverifyWith(password: string): AxiosRequestConfig {
  return { [PASSWORD]: password } as AxiosRequestConfig;
}

/** Asks the user to re-verify; resolves once they have, rejects if they cancel. */
export type ReverifyPrompter = () => Promise<void>;

let prompter: ReverifyPrompter | null = null;
let pending: Promise<void> | null = null;

/** Registers the dialog that asks (null to unregister). */
export function setReverifyPrompter(next: ReverifyPrompter | null): void {
  prompter = next;
  // A prompt from the old dialog can't be answered any more.
  pending = null;
}

/** One prompt at a time: requests that need it together share it. */
function promptOnce(): Promise<void> {
  if (!prompter) return Promise.reject(new Error("Re-verification isn't available here."));
  pending ??= prompter().finally(() => {
    pending = null;
  });
  return pending;
}

/**
 * The error body, parsed: blob downloads (the CSV exports) carry their
 * JSON error as a Blob, which is replaced with the parsed body so the
 * caller can show its message.
 */
async function errorCode(error: AxiosError): Promise<string | null> {
  const response = error.response;
  if (!response) return null;
  if (typeof Blob !== "undefined" && response.data instanceof Blob) {
    try {
      response.data = JSON.parse(await response.data.text());
    } catch {
      return null;
    }
  }
  const data = response.data as { error?: { code?: string } } | undefined;
  return data?.error?.code ?? null;
}

/**
 * Run a request that ends every session (swap.ts), asking "Confirm it's you"
 * between two tries rather than inside one: while a swap is under way, a 401
 * waits for it, and the dialog's own requests would wait for ever. `request`
 * must pass on the config it's given.
 */
export async function withReverification<T>(
  request: (noPrompt: AxiosRequestConfig) => Promise<T>,
): Promise<T> {
  const noPrompt = { [REVERIFIED]: true } as AxiosRequestConfig;
  try {
    return await request(noPrompt);
  } catch (error) {
    if ((await errorCode(error as AxiosError)) !== "reverification_required") throw error;
    try {
      await promptOnce();
    } catch {
      throw error;
    }
    return request(noPrompt);
  }
}

/** The response-error handler: re-verify, then retry once. */
export async function onReverifyError(client: AxiosInstance, error: AxiosError): Promise<unknown> {
  const config = error.config as ReverifyConfig | undefined;
  if (error.response?.status !== 403 || !config || config[REVERIFIED]) {
    return Promise.reject(error);
  }
  if ((await errorCode(error)) !== "reverification_required") {
    return Promise.reject(error);
  }
  config[REVERIFIED] = true;

  let verified = false;
  const password = config[PASSWORD];
  if (password) {
    try {
      await client.post(REVERIFY_PATH, { password });
      verified = true;
    } catch (reverifyError) {
      // A two-factor account needs a code instead: the dialog asks. Any
      // other failure (a wrong password) is the form's to show.
      const field = (reverifyError as AxiosError<{ error?: { field?: string } }>).response?.data
        ?.error?.field;
      if (field !== "code") return Promise.reject(reverifyError);
    }
  }
  if (!verified) {
    try {
      await promptOnce();
    } catch {
      // Cancelled: the action fails with its own "Confirm it's you" error.
      return Promise.reject(error);
    }
  }
  return client.request(config);
}

/** Test hook. */
export function __resetReverify(): void {
  prompter = null;
  pending = null;
}
