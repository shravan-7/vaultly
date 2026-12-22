import { afterEach, describe, expect, it, vi } from "vitest";
import { getErrorMessage } from "@/lib/api-errors";
import { PasskeyCancelled, createPasskey, getPasskey, toBase64url, toBytes } from "./webauthn";

const bytes = (...values: number[]) => Uint8Array.from(values).buffer;

function stubCredentials(credentials: Partial<CredentialsContainer>) {
  vi.stubGlobal("navigator", { credentials });
}

afterEach(() => vi.unstubAllGlobals());

describe("base64url", () => {
  it("round-trips bytes that need its own alphabet and no padding", () => {
    const raw = bytes(0xfb, 0xff, 0xfe, 0x00);
    expect(toBase64url(raw)).toBe("-__-AA");
    expect(Array.from(toBytes("-__-AA"))).toEqual([0xfb, 0xff, 0xfe, 0x00]);
  });
});

describe("getPasskey", () => {
  it("hands the browser bytes and the API JSON", async () => {
    const get = vi.fn().mockResolvedValue({
      id: "AQI",
      rawId: bytes(1, 2),
      type: "public-key",
      authenticatorAttachment: null,
      response: {
        clientDataJSON: bytes(3),
        authenticatorData: bytes(4),
        signature: bytes(5),
        userHandle: null,
      },
    });
    stubCredentials({ get });
    const answer = await getPasskey({
      challenge: "CQ",
      rpId: "vaultly.test",
      allowCredentials: [{ type: "public-key", id: "AQI" }],
    });
    const publicKey = get.mock.lastCall?.[0].publicKey;
    expect(Array.from(publicKey.challenge)).toEqual([9]);
    expect(Array.from(publicKey.allowCredentials[0].id)).toEqual([1, 2]);
    expect(publicKey.rpId).toBe("vaultly.test");
    expect(JSON.parse(JSON.stringify(answer))).toEqual({
      id: "AQI",
      rawId: "AQI",
      type: "public-key",
      clientExtensionResults: {},
      response: { clientDataJSON: "Aw", authenticatorData: "BA", signature: "BQ" },
    });
  });

  it("says a closed prompt was cancelled", async () => {
    stubCredentials({ get: vi.fn().mockRejectedValue(new DOMException("no", "NotAllowedError")) });
    await expect(getPasskey({ challenge: "CQ" })).rejects.toBeInstanceOf(PasskeyCancelled);
  });
});

describe("createPasskey", () => {
  it("explains a passkey that's there already, in the words the page shows", async () => {
    stubCredentials({
      create: vi.fn().mockRejectedValue(new DOMException("no", "InvalidStateError")),
    });
    const error = await createPasskey({
      challenge: "CQ",
      user: { id: "AQ", name: "a@b.c", displayName: "a@b.c" },
    }).catch((e: unknown) => e);
    expect(getErrorMessage(error)).toMatch(/already has a passkey/);
  });
});
