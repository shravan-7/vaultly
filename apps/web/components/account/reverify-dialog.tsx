"use client";

import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Modal, buttonStyles, fieldErrorStyles, fieldStyles, labelStyles } from "@/components/app";
import { toast } from "@/components/app/toast";
import { ProviderMark } from "@/components/auth/provider-buttons";
import { useMe } from "@/lib/account/hooks";
import { getErrorMessage } from "@/lib/api-errors";
import { setReverifyPrompter } from "@/lib/auth/reverify";
import { reverifyService } from "@/services/reverify";
import {
  PROVIDERS,
  PROVIDER_NAMES,
  oauthErrorMessage,
  oauthService,
  providerName,
  type Provider,
} from "@/services/oauth";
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
 * two-factor on, a code from the authenticator, by email, or a backup code.
 * Confirming lasts ten minutes for this session, and the action is retried.
 *
 * An account without a password (made with Google or GitHub, Slice 4.7)
 * confirms with a connected account instead: that leaves the page for the
 * provider and comes back here, confirmed, to try the action again.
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
  const usesCode = Boolean(status.data && (status.data.totpEnabled || status.data.emailEnabled));
  const hasEmail = Boolean(status.data?.emailEnabled);
  // Signed up with a provider and no password yet (Slices 4.6, 4.7): it
  // confirms with a connected account.
  const me = useMe();
  const noPassword = !unknown && !usesCode && me.data?.hasPassword === false;
  const methods = useQuery({
    queryKey: ["sign-in-methods"],
    queryFn: () => oauthService.signInMethods(),
    enabled: open && noPassword,
  });
  const linked = PROVIDERS.filter((p) => methods.data?.accounts.some((a) => a.provider === p));

  // Back from confirming with a provider: say how it went, once. (On the
  // security settings, that page says it.)
  const announced = useRef(false);
  useEffect(() => {
    if (announced.current) return;
    announced.current = true;
    const params = new URLSearchParams(window.location.search);
    const reverified = params.get("reverified");
    const error = params.get("oauth_error");
    if (reverified) {
      toast.success("Confirmed", "Try that again: you won't be asked for 10 minutes.");
    } else if (error && window.location.pathname !== "/settings/security") {
      toast.error(
        `Couldn't confirm with ${providerName(params.get("provider"))}`,
        oauthErrorMessage(error, params.get("provider")),
      );
    } else {
      return;
    }
    params.delete("reverified");
    params.delete("oauth_error");
    params.delete("provider");
    const rest = params.toString();
    window.history.replaceState(null, "", window.location.pathname + (rest ? `?${rest}` : ""));
  }, []);

  const confirmWith = async (provider: Provider) => {
    setBusy(true);
    setError(null);
    try {
      const url = await oauthService.reverify(
        provider,
        window.location.pathname + window.location.search,
      );
      window.location.assign(url);
    } catch (err) {
      setError(getErrorMessage(err));
      setBusy(false);
    }
  };

  const finish = (ok: boolean) => {
    const p = pendingRef.current;
    pendingRef.current = null;
    setPending(null);
    setSecret("");
    setError(null);
    setSent(false);
    if (!p) return;
    if (ok) p.resolve();
    else p.reject(new Error("Cancelled"));
  };

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      await reverifyService.reverify(usesCode ? { code: secret.trim() } : { password: secret });
      finish(true);
    } catch (err) {
      setError(getErrorMessage(err));
      setSecret("");
    } finally {
      setBusy(false);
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
            : usesCode
              ? "Enter a code from your authenticator app or email, or a backup code. You won't be asked again for 10 minutes."
              : noPassword
                ? "You sign in with a connected account, so confirm with it. You'll come back here; then try again."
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
        {noPassword ? (
          <div className="space-y-3">
            {linked.map((provider) => (
              <button
                key={provider}
                type="button"
                className={`${buttonStyles.outline} w-full`}
                onClick={() => void confirmWith(provider)}
                disabled={busy}
              >
                <ProviderMark provider={provider} />
                Confirm with {PROVIDER_NAMES[provider]}
              </button>
            ))}
          </div>
        ) : (
          <div>
            <label htmlFor="reverify-secret" className={labelStyles}>
              {usesCode ? "Code" : "Your password"}
            </label>
            <input
              id="reverify-secret"
              key={usesCode ? "code" : "password"}
              type={usesCode ? "text" : "password"}
              autoComplete={usesCode ? "one-time-code" : "current-password"}
              inputMode={usesCode ? "text" : undefined}
              maxLength={usesCode ? 24 : 256}
              autoFocus
              value={secret}
              onChange={(e) => setSecret(e.target.value)}
              disabled={busy || unknown}
              aria-invalid={error ? true : undefined}
              aria-describedby={error ? "reverify-error" : undefined}
              className={`${fieldStyles} mt-2`}
            />
          </div>
        )}
        {sent && (
          <p className="text-env-cream-mid text-[13px]">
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
            disabled={busy || unknown || noPassword || secret.trim() === ""}
          >
            {busy ? "Checking…" : "Confirm"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
