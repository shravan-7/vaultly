"use client";

import { useEffect, useState } from "react";
import { useSession } from "@/lib/auth";
import { sendTwoFactorCodeRequest } from "@/lib/auth/service";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";

const fieldClass =
  "font-mono tabular-nums placeholder:text-faint border-border-subtle bg-card text-foreground focus:border-sage mt-2 w-full rounded-lg border px-3 py-2.5 text-[13px] tracking-[0.12em] transition-colors disabled:cursor-not-allowed disabled:opacity-50";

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
  email,
  methods,
  onSignedIn,
  onExpired,
  onUseDifferentAccount,
}: {
  mfaToken: string;
  email?: string;
  methods: string[];
  onSignedIn: () => void;
  onExpired: (message: string) => void;
  onUseDifferentAccount: () => void;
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
      <p aria-live="polite" className="text-muted-foreground text-[13px] leading-relaxed">
        {useBackup
          ? "Enter one of the backup codes you saved when you turned on two-factor authentication. Each works once."
          : sent
            ? "We emailed a 6-digit code to your address. It works for 10 minutes."
            : hasApp && hasEmail
              ? "Enter the 6-digit code from your authenticator app, or have one emailed to you."
              : hasEmail
                ? "We'll email you a 6-digit code."
                : "Enter the 6-digit code from your authenticator app."}{" "}
        {email && (
          <span className="text-foreground font-mono text-[12.5px] tabular-nums">{email}</span>
        )}
      </p>
      {error && (
        <p role="alert" className="text-error font-mono text-[12px] leading-relaxed tabular-nums">
          {error}
        </p>
      )}
      <div>
        <label htmlFor="two-factor-code">
          <span className="microcap block">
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
        className="bg-sage-pill text-sage-pill-foreground hover:bg-sage-pill-hover inline-flex h-11 w-full items-center justify-center rounded-lg px-6 text-[13px] font-medium transition-colors disabled:pointer-events-none disabled:opacity-50"
      >
        {busy ? "Checking…" : "Verify"}
      </button>
      {hasEmail && !useBackup && (
        <button
          type="button"
          onClick={() => void sendCode()}
          disabled={wait > 0}
          className="border-border-subtle text-foreground hover:border-sage hover:bg-muted inline-flex h-10 w-full items-center justify-center rounded-lg border px-6 text-[13px] font-medium transition-colors disabled:opacity-50"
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
        className="decoration-sage-wash text-sage hover:text-foreground block text-[13px] underline underline-offset-[4px] transition-colors"
      >
        {useBackup ? "Use a 6-digit code instead" : "Use a backup code instead"}
      </button>
      <button
        type="button"
        onClick={onUseDifferentAccount}
        className="text-muted-foreground hover:text-foreground block text-[13px] underline underline-offset-[4px] transition-colors"
      >
        Use a different account
      </button>
    </form>
  );
}
