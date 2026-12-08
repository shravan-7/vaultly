"use client";

import { useState } from "react";
import { useSession } from "@/lib/auth";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";

const fieldClass =
  "env-num placeholder:text-env-ink-dim border-env-cream-line bg-env-cream text-env-ink focus:border-env-indigo mt-2 w-full rounded-sm border px-3 py-2.5 text-[13px] tracking-[0.12em] transition-colors focus:outline-none disabled:cursor-not-allowed disabled:opacity-50";

/**
 * TwoFactorStep - the second sign-in step (Slice 4.2)
 *
 * After a correct password for an account with two-factor on: a 6-digit
 * code from the authenticator app, or one of the backup codes. A challenge
 * expires after a few minutes or a few wrong codes; then the user starts
 * over with their password (onExpired).
 */
export function TwoFactorStep({
  mfaToken,
  onSignedIn,
  onExpired,
}: {
  mfaToken: string;
  onSignedIn: () => void;
  onExpired: (message: string) => void;
}) {
  const { verifyTwoFactor } = useSession();
  const [useBackup, setUseBackup] = useState(false);
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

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
      <button
        type="button"
        onClick={() => {
          setUseBackup((b) => !b);
          setCode("");
          setError(null);
        }}
        className="env-num decoration-env-indigo-wash text-env-indigo hover:text-env-ink block text-[12px] underline underline-offset-[4px] transition-colors"
      >
        {useBackup ? "Use your authenticator app instead" : "Use a backup code instead"}
      </button>
    </form>
  );
}
