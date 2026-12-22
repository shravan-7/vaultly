/**
 * The browser's side of passkeys (Slice 12.2, API ADR-082). The API speaks
 * WebAuthn's JSON; navigator.credentials wants bytes. Browsers convert
 * between them themselves only recently, so it's done here.
 */

/** What the API asks the browser for, with the token to answer with. */
export interface PasskeyPrompt {
  token: string;
  options: Record<string, unknown>;
}

/** The browser couldn't make or use a passkey; the message is for people. */
export class PasskeyError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "PasskeyError";
  }
}

/** The person closed the browser's prompt, or let it time out. */
export class PasskeyCancelled extends PasskeyError {
  constructor() {
    super("No passkey was used. Try again, or choose another way.");
    this.name = "PasskeyCancelled";
  }
}

/** Whether this browser can use passkeys (never on a page without HTTPS). */
export function passkeysSupported(): boolean {
  return (
    typeof window !== "undefined" &&
    typeof window.PublicKeyCredential === "function" &&
    Boolean(navigator.credentials)
  );
}

export function toBytes(base64url: string): Uint8Array<ArrayBuffer> {
  const binary = atob(base64url.replace(/-/g, "+").replace(/_/g, "/"));
  return Uint8Array.from(binary, (c) => c.charCodeAt(0));
}

export function toBase64url(bytes: ArrayBuffer): string {
  let binary = "";
  for (const byte of new Uint8Array(bytes)) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

interface Descriptor {
  id: string;
}

const descriptors = (list: unknown) =>
  ((list as Descriptor[] | undefined) ?? []).map((d) => ({ ...d, id: toBytes(d.id) }));

/** Run the browser's prompt; its refusals become errors people can read. */
async function ask(
  prompt: () => Promise<Credential | null>,
): Promise<PublicKeyCredential & { response: AuthenticatorResponse }> {
  try {
    const credential = await prompt();
    if (!credential) throw new PasskeyCancelled();
    return credential as PublicKeyCredential;
  } catch (err) {
    const name = (err as Error | undefined)?.name;
    if (name === "NotAllowedError" || name === "AbortError") throw new PasskeyCancelled();
    if (name === "InvalidStateError") {
      throw new PasskeyError(
        "This device or password manager already has a passkey for your account.",
      );
    }
    if (name === "SecurityError") {
      throw new PasskeyError("Passkeys don't work on this address. Open Vaultly at its usual one.");
    }
    if (name === "NotSupportedError" || name === "ConstraintError") {
      throw new PasskeyError("This device can't keep a passkey protected by a PIN or biometric.");
    }
    throw err;
  }
}

function toJSON(credential: PublicKeyCredential, response: Record<string, unknown>) {
  return {
    id: credential.id,
    rawId: toBase64url(credential.rawId),
    type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment ?? undefined,
    clientExtensionResults: {},
    response,
  };
}

/** Make a passkey; resolves with what the API checks. */
export async function createPasskey(options: PasskeyPrompt["options"]): Promise<unknown> {
  const user = options.user as { id: string; name: string; displayName: string };
  const credential = await ask(() =>
    navigator.credentials.create({
      publicKey: {
        ...options,
        challenge: toBytes(options.challenge as string),
        user: { ...user, id: toBytes(user.id) },
        excludeCredentials: descriptors(options.excludeCredentials),
      } as unknown as PublicKeyCredentialCreationOptions,
    }),
  );
  const response = credential.response as AuthenticatorAttestationResponse;
  return toJSON(credential, {
    clientDataJSON: toBase64url(response.clientDataJSON),
    attestationObject: toBase64url(response.attestationObject),
    transports: response.getTransports?.() ?? [],
  });
}

/** Use a passkey; resolves with what the API checks. */
export async function getPasskey(options: PasskeyPrompt["options"]): Promise<unknown> {
  const credential = await ask(() =>
    navigator.credentials.get({
      publicKey: {
        ...options,
        challenge: toBytes(options.challenge as string),
        allowCredentials: descriptors(options.allowCredentials),
      } as unknown as PublicKeyCredentialRequestOptions,
    }),
  );
  const response = credential.response as AuthenticatorAssertionResponse;
  return toJSON(credential, {
    clientDataJSON: toBase64url(response.clientDataJSON),
    authenticatorData: toBase64url(response.authenticatorData),
    signature: toBase64url(response.signature),
    userHandle: response.userHandle ? toBase64url(response.userHandle) : undefined,
  });
}
