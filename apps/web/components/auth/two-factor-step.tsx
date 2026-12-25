"use client";

import { useEffect, useRef, useState } from "react";
import { codeFieldStyles, labelStyles } from "@/components/app/styles";
import { authPrimaryClass, authSecondaryClass } from "@/components/auth/auth-sheet";
import { useSession } from "@/lib/auth";
import { sendTwoFactorCodeRequest } from "@/lib/auth/service";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { passkeysSupported } from "@/lib/auth/webauthn";

const fieldClass = `${codeFieldStyles} mt-2`;

/**
 * TwoFactorStep - the second sign-in step (Slice 4.2)
 *
 * After a correct password for an account with two-factor on: a 6-digit
 * code from the authenticator app, a code sent by email on request (Slice
 * 4.3), a passkey (Slice 12.2), or one of the backup codes. A challenge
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
  const { verifyTwoFactor, verifyWithPasskey } = useSession();
  const hasApp = methods.includes("totp");
  const hasEmail = methods.includes("email");
  const canPasskey = methods.includes("passkey") && passkeysSupported();
  const passkeyUnusable = methods.includes("passkey") && !canPasskey;
  // With a passkey and nothing else, only backup codes can be typed.
  const hasCode = hasApp || hasEmail;
  const [useBackup, setUseBackup] = useState(!hasCode && !canPasskey);
  const showCode = hasCode || useBackup;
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

  // With email as the only second step there's nothing to choose: send it.
  const emailOnly = hasEmail && !hasApp && !canPasskey;
  const autoSent = useRef(false);
  useEffect(() => {
    if (!emailOnly || autoSent.current) return;
    autoSent.current = true;
    void sendCode();
  });

  const submit = async (withPasskey = false) => {
    setError(null);
    setBusy(true);
    try {
      if (withPasskey) await verifyWithPasskey(mfaToken);
      else await verifyTwoFactor(mfaToken, code.trim());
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
      <p aria-live="polite" className="text-muted-foreground text-sm leading-relaxed">
        {passkeyUnusable && !hasCode && "This browser can't use your passkey. "}
        {useBackup
          ? "Enter one of the backup codes you saved when you turned on two-factor authentication. Each works once."
          : sent
            ? "We emailed a 6-digit code to your address. It works for 10 minutes."
            : !hasCode
              ? "Use your passkey to finish signing in."
              : hasApp && hasEmail
                ? "Enter the 6-digit code from your authenticator app, or have one emailed to you."
                : hasEmail
                  ? "Sending a 6-digit code to your email."
                  : "Enter the 6-digit code from your authenticator app."}{" "}
        {email && <span className="text-foreground text-sm tabular-nums">{email}</span>}
      </p>
      {error && (
        <p role="alert" className="text-error text-sm leading-relaxed">
          {error}
        </p>
      )}
      {canPasskey && !useBackup && (
        <button
          type="button"
          autoFocus={!hasCode}
          onClick={() => void submit(true)}
          disabled={busy}
          className={`inline-flex h-11 w-full items-center justify-center rounded-lg px-6 text-sm font-medium transition-colors disabled:pointer-events-none disabled:opacity-50 ${
            hasCode
              ? "border-field text-foreground hover:border-brand hover:bg-muted border"
              : "bg-primary text-primary-foreground hover:bg-primary-hover"
          }`}
        >
          {busy && !hasCode ? "Checking…" : "Use a passkey"}
        </button>
      )}
      {showCode && (
        <div>
          <label htmlFor="two-factor-code">
            <span className={labelStyles}>{useBackup ? "Backup code" : "Authentication code"}</span>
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
      )}
      {showCode && (
        <button type="submit" disabled={busy || code.trim() === ""} className={authPrimaryClass}>
          {busy ? "Checking…" : "Verify"}
        </button>
      )}
      {hasEmail && !useBackup && (
        <button
          type="button"
          onClick={() => void sendCode()}
          disabled={wait > 0}
          className={authSecondaryClass}
        >
          {wait > 0
            ? `Send another in ${wait}s`
            : sent
              ? "Email me another code"
              : "Email me a code"}
        </button>
      )}
      {(hasCode || canPasskey) && (
        <button
          type="button"
          onClick={() => {
            setUseBackup((b) => !b);
            setCode("");
            setError(null);
          }}
          className="text-brand block text-base font-semibold underline-offset-4 hover:underline"
        >
          {!useBackup
            ? "Use a backup code instead"
            : hasCode
              ? "Use a 6-digit code instead"
              : "Use a passkey instead"}
        </button>
      )}
      <button
        type="button"
        onClick={onUseDifferentAccount}
        className="text-muted-foreground hover:text-foreground block text-base underline-offset-4 hover:underline"
      >
        Use a different account
      </button>
    </form>
  );
}
