import type { AxiosRequestConfig } from "axios";
import { apiClient } from "./api-client";
import type { TwoFactorChanged } from "./two-factor";
import { withReverification } from "@/lib/auth/reverify";
import { swapSession } from "@/lib/auth/swap";
import { createPasskey, getPasskey, type PasskeyPrompt } from "@/lib/auth/webauthn";

/** A registered passkey. */
export interface Passkey {
  id: string;
  name: string;
  /** Kept by a password manager on all the person's devices. */
  synced: boolean;
  /** The password changed: it signs in alone again after following it once. */
  needsPassword: boolean;
  createdAt: string;
  lastUsedAt: string | null;
}

export interface PasskeyList {
  /** False when browsers can't use passkeys on this instance's address. */
  available: boolean;
  passkeys: Passkey[];
}

async function prompt(path: string): Promise<PasskeyPrompt> {
  const response = await apiClient.post<{ data: PasskeyPrompt }>(path);
  return response.data.data;
}

/** The signed-in person's passkeys (Slice 12.2, API ADR-082). */
export const passkeyService = {
  async list(): Promise<PasskeyList> {
    const response = await apiClient.get<{ data: PasskeyList }>("/auth/passkeys");
    return response.data.data;
  },

  /**
   * Make a passkey with the browser and keep it. "Confirm it's you" comes
   * first if it's due. It ends every session and hands back this client's
   * new one.
   */
  async add(name: string): Promise<TwoFactorChanged> {
    const { token, options } = await prompt("/auth/passkeys/register/begin");
    const credential = await createPasskey(options);
    return withReverification((noPrompt) =>
      swapSession(async (config) => {
        const response = await apiClient.post<{ data: TwoFactorChanged }>(
          "/auth/passkeys/register/finish",
          { token, credential, name },
          { ...config, ...noPrompt } as AxiosRequestConfig,
        );
        return response.data.data;
      }),
    );
  },

  async rename(id: string, name: string): Promise<void> {
    await apiClient.patch(`/auth/passkeys/${id}`, { name });
  },

  /** Forget a passkey; it ends every session, as adding one does. */
  async remove(id: string): Promise<TwoFactorChanged> {
    return withReverification((noPrompt) =>
      swapSession(async (config) => {
        const response = await apiClient.delete<{ data: TwoFactorChanged }>(
          `/auth/passkeys/${id}`,
          { ...config, ...noPrompt } as AxiosRequestConfig,
        );
        return response.data.data;
      }),
    );
  },

  /** Confirm it's you with a passkey: a code to use, once, as any other. */
  async confirmCode(): Promise<string> {
    const { token, options } = await prompt("/auth/passkeys/confirm/begin");
    const credential = await getPasskey(options);
    const response = await apiClient.post<{ data: { code: string } }>(
      "/auth/passkeys/confirm/finish",
      { token, credential },
    );
    return response.data.data.code;
  },
};
