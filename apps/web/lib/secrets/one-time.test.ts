import { describe, expect, it } from "vitest";
import { oneTimeCode, parseOneTimeKey } from "./one-time";

const codeAt = (raw: string, seconds: number) => {
  const key = parseOneTimeKey(raw);
  if (!key) throw new Error("not a key");
  return oneTimeCode(key, seconds * 1000);
};

const base32 = (text: string) => {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  const bits = [...text].map((c) => c.charCodeAt(0).toString(2).padStart(8, "0")).join("");
  return (bits.match(/.{1,5}/g) ?? []).map((b) => alphabet[parseInt(b.padEnd(5, "0"), 2)]).join("");
};
const DIGITS = "1234567890";
const address = (algorithm: string, bytes: number) =>
  `otpauth://totp/x?secret=${base32(DIGITS.repeat(7).slice(0, bytes))}&algorithm=${algorithm}&digits=8`;

describe("oneTimeCode", () => {
  // RFC 6238, appendix B.
  it.each([
    ["SHA1", 20, 59, "94287082"],
    ["SHA256", 32, 59, "46119246"],
    ["SHA512", 64, 59, "90693936"],
    ["SHA1", 20, 1111111109, "07081804"],
    ["SHA256", 32, 2000000000, "90698825"],
    ["SHA512", 64, 20000000000, "47863826"],
  ])("makes the RFC's code for %s at %i bytes, %i s", async (algorithm, bytes, at, code) => {
    expect(await codeAt(address(algorithm, bytes), at)).toBe(code);
  });

  it("makes six digits every 30 seconds unless told otherwise", async () => {
    const raw = ` ${base32(DIGITS.repeat(2)).toLowerCase()} `;
    expect(parseOneTimeKey(raw)).toMatchObject({ digits: 6, period: 30, algorithm: "SHA-1" });
    expect(await codeAt(raw, 59)).toBe("287082");
  });
});

describe("parseOneTimeKey", () => {
  it.each([
    "",
    "123456",
    "otpauth://hotp/x?secret=JBSWY3DPEHPK3PXP",
    "steam://JBSWY3DPEHPK3PXP",
    "otpauth://totp/x?secret=JBSWY3DPEHPK3PXP&digits=12",
    "otpauth://totp/x?secret=JBSWY3DPEHPK3PXP&algorithm=MD5",
  ])("refuses %j", (raw) => {
    expect(parseOneTimeKey(raw)).toBeNull();
  });
});
