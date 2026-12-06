import { describe, expect, it } from "vitest";
import {
  MAX_PASSWORD_LENGTH,
  MIN_PASSWORD_LENGTH,
  getPasswordStrength,
  newPasswordSchema,
} from "./password-policy";

describe("password policy", () => {
  it("matches the API's bounds (12–128)", () => {
    expect(MIN_PASSWORD_LENGTH).toBe(12);
    expect(MAX_PASSWORD_LENGTH).toBe(128);
    expect(newPasswordSchema.safeParse("a".repeat(11)).success).toBe(false);
    expect(newPasswordSchema.safeParse("a".repeat(12)).success).toBe(true);
    expect(newPasswordSchema.safeParse("a".repeat(128)).success).toBe(true);
    expect(newPasswordSchema.safeParse("a".repeat(129)).success).toBe(false);
  });

  it("reads strength from length and character classes", () => {
    expect(getPasswordStrength("")).toBeNull();
    expect(getPasswordStrength("short")?.label).toBe("weak");
    expect(getPasswordStrength("alllowercaseletters")?.label).toBe("weak");
    expect(getPasswordStrength("Lowercase1letters")?.label).toBe("good");
    expect(getPasswordStrength("Lowercase1letters!")).toEqual({ label: "strong", met: 4 });
  });
});
