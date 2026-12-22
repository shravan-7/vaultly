"use client";

import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Modal, buttonStyles, fieldErrorStyles, fieldStyles, labelStyles } from "@/components/app";
import { useMe } from "@/lib/account/hooks";
import { getErrorMessage } from "@/lib/api-errors";
import { setReverifyPrompter } from "@/lib/auth/reverify";
import { passkeysSupported } from "@/lib/auth/webauthn";
import { passkeyService } from "@/services/passkeys";
import { reverifyService } from "@/services/reverify";
import { twoFactorService } from "@/services/two-factor";

interface Pending {
  resolve: () => void;
  reject: (reason: Error) => void;
}

/**
 * ReverifyDialog - "Confirm it's you" before a sensitive action (Slice 4.4)
 *
 * Mounted once in the app shell. When an action answers
 * reverification_required, the API client asks here: the password, or with
 * two-factor on, a passkey, a code from the authenticator or by email, or a
 * backup code.
 * Confirming lasts ten minutes for this session, and the action is retried.
 *
 * An account without a password (made with Google or GitHub, Slice 4.7)
 * confirms with a code emailed to it instead.
 */
export function ReverifyDialog() {
  const [pending, setPending] = useState<Pending | null>(null);
  const pendingRef = useRef<Pending | null>(null);
  const [secret, setSecret] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);

  useEffect(() => {
    setReverifyPrompter(
      () =>
        new Promise<void>((resolve, reject) => {
          const next = { resolve, reject };
          pendingRef.current = next;
          setPending(next);
        }),
    );
    return () => {
      // Unmounted while asking (signed out, left the app): the action fails
      // rather than waiting forever.
      const p = pendingRef.current;
      pendingRef.current = null;
      p?.reject(new Error("Cancelled"));
      setReverifyPrompter(null);
    };
  }, []);

  const open = pending !== null;
  const status = useQuery({
    queryKey: ["two-factor", "status"],
    queryFn: () => twoFactorService.status(),
    enabled: open,
  });
  // Until the account is known (or if that failed), nothing can be entered.
  const unknown = status.isPending || status.isError;
  // Signed up with Google or GitHub and no password yet (Slices 4.6,
  // 4.7): a code emailed to the account's address (API ADR-054).
  const me = useMe();
  const noPassword =
    !unknown &&
    !status.data?.totpEnabled &&
    !status.data?.emailEnabled &&
    !status.data?.passkeysEnabled &&
    me.data?.hasPassword === false;
  const usesCode =
    noPassword ||
    Boolean(
      status.data &&
      (status.data.totpEnabled || status.data.emailEnabled || status.data.passkeysEnabled),
    );
  const canPasskey = Boolean(status.data?.passkeysEnabled) && passkeysSupported();
  // A passkey and no other second factor: only backup codes can be typed.
  const onlyBackup =
    Boolean(status.data?.passkeysEnabled) &&
    !status.data?.totpEnabled &&
    !status.data?.emailEnabled;
  const hasEmail = noPassword || Boolean(status.data?.emailEnabled);

  const finish = (ok: boolean) => {
    const p = pendingRef.current;
    pendingRef.current = null;
    setPending(null);
    setSecret("");
    setError(null);
    setSent(false);
    setBusy(false);
    if (!p) return;
    if (ok) p.resolve();
    else p.reject(new Error("Cancelled"));
  };

  const submit = async (withPasskey = false) => {
    // Closed meanwhile (Escape during the browser's prompt): the answer is for
    // a question no longer asked.
    const asked = pendingRef.current;
    const current = () => pendingRef.current === asked;
    setBusy(true);
    setError(null);
    try {
      if (withPasskey) await reverifyService.reverify({ code: await passkeyService.confirmCode() });
      else
        await reverifyService.reverify(usesCode ? { code: secret.trim() } : { password: secret });
      if (current()) finish(true);
    } catch (err) {
      if (!current()) return;
      setError(getErrorMessage(err));
      setSecret("");
    } finally {
      if (current()) setBusy(false);
    }
  };

  const sendCode = async () => {
    setError(null);
    try {
      await twoFactorService.sendConfirmCode();
      setSent(true);
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={(next) => {
        if (!next) finish(false);
      }}
      title="Confirm it's you"
      description={
        status.isError
          ? "Couldn't check your account. Close this and try again."
          : status.isPending
            ? "Checking your account…"
            : noPassword
              ? "We'll email you a code: you sign in with Google or GitHub, so there's no password to ask for. You won't be asked again for 10 minutes."
              : onlyBackup
                ? canPasskey
                  ? "Use your passkey, or enter a backup code. You won't be asked again for 10 minutes."
                  : "This browser can't use your passkey. Enter a backup code. You won't be asked again for 10 minutes."
                : usesCode
                  ? canPasskey
                    ? "Use your passkey, or enter a code from your authenticator app or email, or a backup code. You won't be asked again for 10 minutes."
                    : "Enter a code from your authenticator app or email, or a backup code. You won't be asked again for 10 minutes."
                  : "Enter your password. You won't be asked again for 10 minutes."
      }
      width="sm"
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (secret.trim() !== "") void submit();
        }}
        className="space-y-4"
      >
        {canPasskey && (
          <button
            type="button"
            autoFocus
            className={`${buttonStyles.primary} w-full`}
            onClick={() => void submit(true)}
            disabled={busy}
          >
            Use a passkey
          </button>
        )}
        <div>
          <label htmlFor="reverify-secret" className={labelStyles}>
            {onlyBackup ? "Backup code" : usesCode ? "Code" : "Your password"}
          </label>
          <input
            id="reverify-secret"
            key={usesCode ? "code" : "password"}
            type={usesCode ? "text" : "password"}
            autoComplete={usesCode ? "one-time-code" : "current-password"}
            inputMode={usesCode ? "text" : undefined}
            maxLength={usesCode ? 24 : 256}
            autoFocus={!canPasskey}
            value={secret}
            onChange={(e) => setSecret(e.target.value)}
            disabled={busy || unknown}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? "reverify-error" : undefined}
            className={`${fieldStyles} mt-2`}
          />
        </div>
        {sent && (
          <p className="text-muted-foreground text-[13px]">
            We emailed you a code. It works for 10 minutes.
          </p>
        )}
        {error && (
          <p id="reverify-error" role="alert" className={fieldErrorStyles}>
            {error}
          </p>
        )}
        <div className="mt-6 flex flex-wrap justify-end gap-3">
          {hasEmail && (
            <button
              type="button"
              className={`${buttonStyles.outline} mr-auto`}
              onClick={() => void sendCode()}
              disabled={busy}
            >
              {sent ? "Email another code" : "Email me a code"}
            </button>
          )}
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => finish(false)}
            disabled={busy}
          >
            Cancel
          </button>
          <button
            type="submit"
            className={buttonStyles.primary}
            disabled={busy || unknown || secret.trim() === ""}
          >
            {busy ? "Checking…" : "Confirm"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
