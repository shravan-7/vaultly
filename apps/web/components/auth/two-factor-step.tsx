"use client";

import { useEffect, useState } from "react";
import { useSession } from "@/lib/auth";
import { sendTwoFactorCodeRequest } from "@/lib/auth/service";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";

const fieldClass =
  "env-num placeholder:text-env-ink-dim border-env-cream-line bg-env-cream text-env-ink focus:border-env-indigo mt-2 w-full rounded-sm border px-3 py-2.5 text-[13px] tracking-[0.12em] transition-colors focus:outline-none disabled:cursor-not-allowed disabled:opacity-50";

/**
 * TwoFactorStep - the second sign-in step (Slice 4.2)
 *
 * After a correct password for an account with two-factor on: a 6-digit
 * code from the authenticator app, a code sent by email on request (Slice
 * 4.3), or one of the backup codes. A challenge
 * expires after a few minutes or a few wrong codes; then the user starts
 * over with their password (onExpired).
 */
export function TwoFactorStep({
  mfaToken,
  methods,
  onSignedIn,
  onExpired,
}: {
  mfaToken: string;
  methods: string[];
  onSignedIn: () => void;
  onExpired: (message: string) => void;
}) {
  const { verifyTwoFactor } = useSession();
  const hasApp = methods.includes("totp");
  const hasEmail = methods.includes("email");
  const [useBackup, setUseBackup] = useState(false);
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const [wait, setWait] = useState(0);
  useEffect(() => {
    if (wait <= 0) return;
    const id = setTimeout(() => setWait((w) => w - 1), 1000);
    return () => clearTimeout(id);
  }, [wait]);

  const sendCode = async () => {
    setError(null);
    try {
      await sendTwoFactorCodeRequest(mfaToken);
      setSent(true);
      setWait(60);
    } catch (err) {
      if (getErrorCode(err) === "invalid_auth") {
        onExpired("That sign-in expired. Enter your password again.");
        return;
      }
      setError(getErrorMessage(err));
    }
  };

  const submit = async () => {
    setError(null);
    setBusy(true);
    try {
      await verifyTwoFactor(mfaToken, code.trim());
      onSignedIn();
    } catch (err) {
      const errorCode = getErrorCode(err);
      if (errorCode === "invalid_auth") {
        onExpired("That sign-in expired. Enter your password again.");
      } else if (errorCode === "account_locked") {
        onExpired("Too many failed attempts. Try again later, or reset your password.");
      } else {
        setError(getErrorMessage(err));
        setCode("");
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
      className="space-y-5"
    >
      <p className="env-num text-env-ink-mid text-[12.5px] leading-relaxed">
        {useBackup
          ? "Enter one of the backup codes you saved when you turned on two-factor authentication. Each works once."
          : sent
            ? "We emailed you a 6-digit code. It works for 10 minutes."
            : hasApp && hasEmail
              ? "Enter the 6-digit code from your authenticator app, or have one emailed to you."
              : hasEmail
                ? "We'll email you a 6-digit code."
                : "Enter the 6-digit code from your authenticator app."}
      </p>
      {error && (
        <p role="alert" className="env-num text-env-red-print text-[12px] leading-relaxed">
          {error}
        </p>
      )}
      <div>
        <label htmlFor="two-factor-code">
          <span className="env-num text-env-ink-mid block text-[10px] tracking-[0.18em] uppercase">
            {useBackup ? "Backup code" : "Authentication code"}
          </span>
        </label>
        <input
          id="two-factor-code"
          // Remounted when switching, so the right keyboard and autofill apply.
          key={useBackup ? "backup" : "totp"}
          autoFocus
          value={code}
          onChange={(e) => setCode(e.target.value)}
          disabled={busy}
          autoComplete={useBackup ? "off" : "one-time-code"}
          inputMode={useBackup ? "text" : "numeric"}
          maxLength={useBackup ? 24 : 6}
          placeholder={useBackup ? "xxxx-xxxx-xxxx-xxxx" : "123456"}
          className={fieldClass}
        />
      </div>
      <button
        type="submit"
        disabled={busy || code.trim() === ""}
        className="env-num bg-env-indigo text-env-cream hover:bg-env-indigo-bright inline-flex h-11 w-full items-center justify-center rounded-sm px-6 text-[13px] font-semibold tracking-wide transition-colors disabled:pointer-events-none disabled:opacity-50"
      >
        {busy ? "Checking…" : "Verify"}
      </button>
      {hasEmail && !useBackup && (
        <button
          type="button"
          onClick={() => void sendCode()}
          disabled={wait > 0}
          className="env-num border-env-cream-line text-env-ink hover:border-env-indigo inline-flex h-10 w-full items-center justify-center rounded-sm border px-6 text-[12.5px] font-semibold transition-colors disabled:opacity-50"
        >
          {wait > 0
            ? `Send another in ${wait}s`
            : sent
              ? "Email me another code"
              : "Email me a code"}
        </button>
      )}
      <button
        type="button"
        onClick={() => {
          setUseBackup((b) => !b);
          setCode("");
          setError(null);
        }}
        className="env-num decoration-env-indigo-wash text-env-indigo hover:text-env-ink block text-[12px] underline underline-offset-[4px] transition-colors"
      >
        {useBackup ? "Use a 6-digit code instead" : "Use a backup code instead"}
      </button>
    </form>
  );
}
