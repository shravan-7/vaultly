/**
 * One-time codes (RFC 6238), made here from the key a login stores. The key is
 * what an authenticator app is set up with: base32 text, or the
 * otpauth://totp/ address in a QR code. The API checks the same shapes
 * (internal/service/one_time_key.go).
 */

export interface OneTimeKey {
  key: Uint8Array<ArrayBuffer>;
  algorithm: "SHA-1" | "SHA-256" | "SHA-512";
  digits: number;
  /** Seconds each code lasts. */
  period: number;
}

const ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
const ALGORITHMS = { SHA1: "SHA-1", SHA256: "SHA-256", SHA512: "SHA-512" } as const;

function decodeBase32(text: string): Uint8Array<ArrayBuffer> | null {
  const chars = text.toUpperCase().replace(/[\s=-]/g, "");
  const out: number[] = [];
  let bits = 0;
  let value = 0;
  for (const char of chars) {
    const i = ALPHABET.indexOf(char);
    if (i < 0) return null;
    value = ((value << 5) | i) & 0xfff;
    bits += 5;
    if (bits >= 8) {
      bits -= 8;
      out.push((value >> bits) & 0xff);
    }
  }
  return out.length >= 5 ? Uint8Array.from(out) : null;
}

const within = (text: string | null, fallback: number, lo: number, hi: number) => {
  if (!text) return fallback;
  const n = Number(text);
  return Number.isInteger(n) && n >= lo && n <= hi ? n : null;
};

/** Reads a stored key, or null if codes can't be made from it. */
export function parseOneTimeKey(raw: string): OneTimeKey | null {
  const text = raw.trim();
  if (!text.includes("://")) {
    const key = decodeBase32(text);
    return key && { key, algorithm: "SHA-1", digits: 6, period: 30 };
  }
  const match = /^otpauth:\/\/totp(?:\/[^?]*)?\?([^#]*)/i.exec(text);
  if (!match) return null;
  const params = new URLSearchParams(match[1]);
  const key = decodeBase32(params.get("secret") ?? "");
  const name = (params.get("algorithm") || "SHA1").toUpperCase();
  const algorithm = name in ALGORITHMS ? ALGORITHMS[name as keyof typeof ALGORITHMS] : null;
  const digits = within(params.get("digits"), 6, 6, 8);
  const period = within(params.get("period"), 30, 1, 300);
  return key && algorithm && digits && period ? { key, algorithm, digits, period } : null;
}

/** The code at a moment (epoch ms). */
export async function oneTimeCode(otp: OneTimeKey, at: number): Promise<string> {
  const counter = new DataView(new ArrayBuffer(8));
  counter.setBigUint64(0, BigInt(Math.floor(at / 1000 / otp.period)));
  const key = await crypto.subtle.importKey(
    "raw",
    otp.key,
    { name: "HMAC", hash: otp.algorithm },
    false,
    ["sign"],
  );
  const mac = new DataView(await crypto.subtle.sign("HMAC", key, counter.buffer));
  const offset = mac.getUint8(mac.byteLength - 1) & 0xf;
  const number = (mac.getUint32(offset) & 0x7fffffff) % 10 ** otp.digits;
  return String(number).padStart(otp.digits, "0");
}

/** Browsers make codes only on https:// and localhost. */
export const canMakeCodes = () => typeof crypto !== "undefined" && !!crypto.subtle;

/** Whether a value of any field is a one-time key's address. */
export const isOneTimeAddress = (value: string) => /^\s*otpauth:\/\/totp/i.test(value);
