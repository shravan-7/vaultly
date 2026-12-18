/**
 * generateSecretValue - a value worth keeping, made on the spot
 *
 * For sensitive single-line fields (a password, an API key): the one
 * reflex every secrets product trains. Generated in the page with
 * WebCrypto — the value never exists server-side until it's stored
 * like any other.
 *
 * The charset omits the characters people misread and mistype (0/O,
 * 1/l/I), because these values get transcribed by humans into login
 * forms. Rejection sampling keeps the distribution uniform — a plain
 * `%` would favor the front of the charset.
 */

export const CHARSET = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%^&*_-+=";

/** 24 characters: ~140 bits of entropy at this charset's size. */
export const GENERATED_VALUE_LENGTH = 24;

export function generateSecretValue(length: number = GENERATED_VALUE_LENGTH): string {
  if (length <= 0) return "";
  const chars: string[] = [];
  // Values at or above this bound would bias the modulo; reject them.
  const bound = 256 - (256 % CHARSET.length);
  while (chars.length < length) {
    const bytes = new Uint8Array(length);
    crypto.getRandomValues(bytes);
    for (const b of bytes) {
      if (b >= bound) continue;
      chars.push(CHARSET.charAt(b % CHARSET.length));
      if (chars.length === length) break;
    }
  }
  return chars.join("");
}
