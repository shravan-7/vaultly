"use client";

import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import QRCode from "qrcode";
import { Copy, Download, ShieldCheck, ShieldOff } from "lucide-react";
import { LoadError } from "@/components/app/load-error";
import { Modal } from "@/components/app/modal";
import { toast } from "@/components/app/toast";
import { buttonStyles, fieldErrorStyles, fieldStyles, labelStyles } from "@/components/app/styles";
import { ME_QUERY_KEY } from "@/lib/account/hooks";
import { adoptSession } from "@/lib/auth";
import { useMe } from "@/lib/account/hooks";
import { getErrorMessage } from "@/lib/api-errors";
import { passkeysSupported } from "@/lib/auth/webauthn";
import { useLocationValue } from "@/lib/use-location";
import { passkeyService } from "@/services/passkeys";
import { twoFactorService, type TOTPSetup, type TwoFactorChanged } from "@/services/two-factor";

const STATUS_KEY = ["two-factor"] as const;

/**
 * TwoFactorSettings - a second sign-in step (Slices 4.2, 4.3)
 *
 * Two methods, either or both: an authenticator app (set up with a QR
 * code) and codes sent by email. Turning on the first one brings 10 backup
 * codes, shown once; turning off the last one removes them. Turning a
 * method on or off signs out every other device; this one carries on with
 * the session the API hands back.
 */
export function TwoFactorSettings() {
  const status = useQuery({ queryKey: STATUS_KEY, queryFn: () => twoFactorService.status() });
  const me = useMe();
  const [dialog, setDialog] = useState<
    "setup" | "disable" | "regenerate" | "email-setup" | "email-disable" | null
  >(null);

  if (status.isPending) {
    return <div className="bg-muted h-40 animate-pulse rounded-sm" aria-busy="true" />;
  }
  if (status.isError) {
    return <LoadError what="your two-factor settings" onRetry={() => void status.refetch()} />;
  }
  const { totpEnabled, emailEnabled, passkeysEnabled, backupCodesLeft } = status.data;
  // Made with Google or GitHub, with a passkey: there's no password to ask for.
  const noPassword = me.data?.hasPassword === false;
  const on = totpEnabled || emailEnabled || passkeysEnabled;
  const close = () => setDialog(null);

  return (
    <section aria-labelledby="two-factor" className="border-border rounded-sm border">
      <header className="border-border flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
        <div>
          <h2 id="two-factor" className="text-foreground text-[15px] font-semibold">
            Two-factor authentication
          </h2>
          <p className="text-muted-foreground mt-0.5 text-[13px]">
            A second step after your password: a passkey, or a code from an app or by email.
          </p>
        </div>
        <StatusBadge on={on} />
      </header>
      <ul className="divide-border-subtle divide-y">
        <MethodRow
          name="Authenticator app"
          description="A code from an app like 1Password, Google Authenticator or Authy."
          on={totpEnabled}
          onLabel="Set up authenticator app"
          offLabel="Turn off authenticator app"
          onEnable={() => setDialog("setup")}
          onDisable={() => setDialog("disable")}
        />
        <MethodRow
          name="Email codes"
          description="A code sent to your email address when you sign in."
          on={emailEnabled}
          onLabel="Turn on email codes"
          offLabel="Turn off email codes"
          onEnable={() => setDialog("email-setup")}
          onDisable={() => setDialog("email-disable")}
        />
      </ul>
      {on && (
        <div className="border-border flex flex-wrap items-center gap-3 border-t px-5 py-4">
          <p className="text-muted-foreground min-w-0 flex-1 text-[13px]">
            {backupCodesLeft} of 10 backup codes left.
          </p>
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => setDialog("regenerate")}
          >
            New backup codes
          </button>
        </div>
      )}
      <SetupDialog open={dialog === "setup"} onClose={close} />
      <EmailSetupDialog open={dialog === "email-setup"} onClose={close} />
      <ConfirmCodeDialog
        open={dialog === "regenerate"}
        onClose={close}
        canEmail={emailEnabled}
        canPasskey={passkeysEnabled}
        hasApp={totpEnabled}
        noPassword={noPassword}
        title="New backup codes"
        description={
          noPassword
            ? "Your current backup codes stop working. Confirm it's you."
            : "Your current backup codes stop working. Confirm with your password and a code."
        }
        submitLabel="Make new codes"
        doneMessage="New backup codes made"
        run={(password, code) => twoFactorService.regenerate(password, code)}
      />
      <ConfirmCodeDialog
        open={dialog === "disable"}
        onClose={close}
        canEmail={emailEnabled}
        canPasskey={passkeysEnabled}
        hasApp={totpEnabled}
        title="Turn off the authenticator app?"
        description="Every other device is signed out. Confirm with your password and a code."
        submitLabel="Turn off"
        doneMessage="Authenticator app turned off"
        run={(password, code) => twoFactorService.disable(password, code)}
      />
      <ConfirmCodeDialog
        open={dialog === "email-disable"}
        onClose={close}
        canEmail={emailEnabled}
        canPasskey={passkeysEnabled}
        hasApp={totpEnabled}
        title="Turn off email codes?"
        description="Every other device is signed out. Confirm with your password and a code."
        submitLabel="Turn off"
        doneMessage="Email codes turned off"
        run={(password, code) => twoFactorService.disableEmail(password, code)}
      />
    </section>
  );
}

function StatusBadge({ on }: { on: boolean }) {
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-md border px-2 py-0.5 font-mono text-[12px] tabular-nums ${
        on ? "border-sage-line text-sage" : "border-border text-muted-foreground"
      }`}
    >
      {on ? (
        <ShieldCheck size={13} strokeWidth={1.75} aria-hidden="true" />
      ) : (
        <ShieldOff size={13} strokeWidth={1.75} aria-hidden="true" />
      )}
      {on ? "On" : "Off"}
    </span>
  );
}

function MethodRow({
  name,
  description,
  on,
  onLabel,
  offLabel,
  onEnable,
  onDisable,
}: {
  name: string;
  description: string;
  on: boolean;
  onLabel: string;
  offLabel: string;
  onEnable: () => void;
  onDisable: () => void;
}) {
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-4">
      <span className="min-w-0 flex-1">
        <span className="text-foreground block text-[14px]">
          {name} <span className="text-faint text-[12.5px]">· {on ? "on" : "off"}</span>
        </span>
        <span className="text-muted-foreground block text-[12.5px]">{description}</span>
      </span>
      {on ? (
        <button type="button" className={buttonStyles.ghost} onClick={onDisable}>
          {offLabel}
        </button>
      ) : (
        <button type="button" className={buttonStyles.outline} onClick={onEnable}>
          {onLabel}
        </button>
      )}
    </li>
  );
}

/** Adopt the session a change handed back, and refresh the status. */
export function useAfterTwoFactorChange() {
  const queryClient = useQueryClient();
  return (changed: TwoFactorChanged) => {
    if (changed.session) adoptSession(changed.session.accessToken, changed.session.user);
    void queryClient.invalidateQueries({ queryKey: STATUS_KEY });
    // The account's two-factor flag lifts (or brings) the owner and admin
    // gate (Slice 4.5).
    void queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
  };
}

function SetupDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [password, setPassword] = useState("");
  const [setup, setSetup] = useState<TOTPSetup | null>(null);
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const afterChange = useAfterTwoFactorChange();

  const start = useMutation({
    mutationFn: () => twoFactorService.setup(password),
    onSuccess: (s) => {
      setSetup(s);
      setPassword("");
      setError(null);
    },
    onError: (err) => setError(getErrorMessage(err)),
  });
  const enable = useMutation({
    mutationFn: () => twoFactorService.enable(code.trim()),
    onSuccess: (changed) => {
      afterChange(changed);
      setError(null);
      if (changed.backupCodes?.length) {
        setCodes(changed.backupCodes);
      } else {
        // Email codes were on already: the backup codes stay as they are.
        toast.success("Authenticator app turned on", "Other devices were signed out.");
        reset();
        onClose();
      }
    },
    onError: (err) => {
      setError(getErrorMessage(err));
      setCode("");
    },
  });

  function reset() {
    setPassword("");
    setSetup(null);
    setCode("");
    setCodes(null);
    setError(null);
  }
  const close = () => {
    if (start.isPending || enable.isPending) return;
    if (codes) toast.success("Two-factor authentication is on", "Other devices were signed out.");
    reset();
    onClose();
  };

  return (
    <Modal
      open={open}
      onOpenChange={(next) => !next && close()}
      title={codes ? "Save your backup codes" : "Set up an authenticator app"}
      description={
        codes
          ? "Each works once, if you lose your authenticator. They won't be shown again."
          : setup
            ? "Scan the QR code with your authenticator app (or type the key), then enter the code it shows."
            : "Confirm your password to start."
      }
      width="sm"
    >
      {codes ? (
        <BackupCodes codes={codes} onDone={close} />
      ) : setup ? (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            enable.mutate();
          }}
          className="space-y-4"
        >
          <QRImage uri={setup.uri} />
          <div>
            <p className={labelStyles}>Setup key</p>
            <code
              aria-label="Setup key"
              className="text-foreground mt-1.5 block font-mono text-[12.5px] break-all tabular-nums"
            >
              {setup.secret}
            </code>
          </div>
          <div>
            <label htmlFor="setup-code" className={labelStyles}>
              Code from the app
            </label>
            <input
              id="setup-code"
              autoComplete="one-time-code"
              inputMode="numeric"
              maxLength={6}
              value={code}
              onChange={(e) => setCode(e.target.value)}
              disabled={enable.isPending}
              className={`${fieldStyles} mt-2`}
            />
          </div>
          {error && (
            <p role="alert" className={fieldErrorStyles}>
              {error}
            </p>
          )}
          <div className="mt-6 flex justify-end gap-3">
            <button type="button" className={buttonStyles.outline} onClick={close}>
              Cancel
            </button>
            <button
              type="submit"
              className={buttonStyles.primary}
              disabled={enable.isPending || code.trim().length !== 6}
            >
              {enable.isPending ? "Turning on…" : "Turn on"}
            </button>
          </div>
        </form>
      ) : (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            start.mutate();
          }}
          className="space-y-4"
        >
          <div>
            <label htmlFor="setup-password" className={labelStyles}>
              Password
            </label>
            <input
              id="setup-password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              disabled={start.isPending}
              className={`${fieldStyles} mt-2`}
            />
          </div>
          {error && (
            <p role="alert" className={fieldErrorStyles}>
              {error}
            </p>
          )}
          <div className="mt-6 flex justify-end gap-3">
            <button type="button" className={buttonStyles.outline} onClick={close}>
              Cancel
            </button>
            <button
              type="submit"
              className={buttonStyles.primary}
              disabled={start.isPending || password === ""}
            >
              {start.isPending ? "Checking…" : "Continue"}
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
}

/** The otpauth:// URI as a QR code, drawn in the browser. */
function QRImage({ uri }: { uri: string }) {
  const [src, setSrc] = useState<string | null>(null);
  useEffect(() => {
    let live = true;
    void QRCode.toDataURL(uri, { margin: 1, width: 192 }).then((url) => live && setSrc(url));
    return () => {
      live = false;
    };
  }, [uri]);
  return (
    <div className="flex justify-center">
      {src ? (
        // A data: URL; next/image adds nothing here.
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={src}
          alt="QR code for your authenticator app"
          width={192}
          height={192}
          className="rounded-sm bg-white p-1"
        />
      ) : (
        <div className="bg-muted size-48 animate-pulse rounded-sm" aria-busy="true" />
      )}
    </div>
  );
}

export function BackupCodes({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  const text = codes.join("\n");
  return (
    <div className="space-y-4">
      <ul
        aria-label="Backup codes"
        className="border-border grid grid-cols-2 gap-2 rounded-sm border p-4"
      >
        {codes.map((c) => (
          <li key={c} className="text-foreground font-mono text-[13px] tabular-nums">
            {c}
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-3">
        <button
          type="button"
          className={buttonStyles.outline}
          onClick={() =>
            void navigator.clipboard
              .writeText(text)
              .then(() => toast.success("Backup codes copied"))
              .catch(() => toast.error("Couldn't copy", "Select the codes and copy them instead."))
          }
        >
          <Copy size={14} strokeWidth={1.75} aria-hidden="true" />
          Copy
        </button>
        <button
          type="button"
          className={buttonStyles.outline}
          onClick={() => {
            const url = URL.createObjectURL(new Blob([text + "\n"], { type: "text/plain" }));
            const a = document.createElement("a");
            a.href = url;
            a.download = "vaultly-backup-codes.txt";
            a.click();
            URL.revokeObjectURL(url);
          }}
        >
          <Download size={14} strokeWidth={1.75} aria-hidden="true" />
          Download
        </button>
      </div>
      <div className="mt-6 flex justify-end">
        <button type="button" className={buttonStyles.primary} onClick={onDone}>
          I&apos;ve saved them
        </button>
      </div>
    </div>
  );
}

/** Password plus a code (or a backup code), for regenerating or turning off. */
function ConfirmCodeDialog({
  open,
  onClose,
  canEmail,
  canPasskey,
  hasApp,
  noPassword = false,
  title,
  description,
  submitLabel,
  doneMessage,
  run,
}: {
  open: boolean;
  onClose: () => void;
  /** Email codes are on: offer to email a confirmation code. */
  canEmail: boolean;
  /** The account has a passkey: it can confirm instead of a code. */
  canPasskey: boolean;
  /** The authenticator app is on. */
  hasApp: boolean;
  /** The account has no password to ask for. */
  noPassword?: boolean;
  title: string;
  description: string;
  submitLabel: string;
  doneMessage: string;
  run: (password: string, code: string) => Promise<TwoFactorChanged>;
}) {
  const [password, setPassword] = useState("");
  const needsPassword = !noPassword && password === "";
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const afterChange = useAfterTwoFactorChange();
  const [emailed, setEmailed] = useState(false);
  const sendCode = useMutation({
    mutationFn: () => twoFactorService.sendConfirmCode(),
    onSuccess: () => setEmailed(true),
    onError: (err) => setError(getErrorMessage(err)),
  });
  const passkeyUsable = useLocationValue(() => passkeysSupported()) && canPasskey;
  const action = useMutation({
    mutationFn: async (withPasskey: boolean) =>
      run(password, withPasskey ? await passkeyService.confirmCode() : code.trim()),
    onSuccess: (changed) => {
      afterChange(changed);
      if (changed.backupCodes?.length) {
        setCodes(changed.backupCodes);
      } else {
        toast.success(doneMessage, changed.session ? "Other devices were signed out." : undefined);
        close(true);
      }
    },
    onError: (err) => setError(getErrorMessage(err)),
  });

  const close = (force = false) => {
    if (action.isPending && !force) return;
    setPassword("");
    setCode("");
    setCodes(null);
    setError(null);
    setEmailed(false);
    onClose();
  };

  return (
    <Modal
      open={open}
      onOpenChange={(next) => !next && close()}
      title={codes ? "Save your new backup codes" : title}
      description={codes ? "The old ones no longer work. These won't be shown again." : description}
      width="sm"
    >
      {codes ? (
        <BackupCodes codes={codes} onDone={() => close()} />
      ) : (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            action.mutate(false);
          }}
          className="space-y-4"
        >
          {!noPassword && (
            <div>
              <label htmlFor="confirm-password" className={labelStyles}>
                Password
              </label>
              <input
                id="confirm-password"
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={action.isPending}
                className={`${fieldStyles} mt-2`}
              />
            </div>
          )}
          <div>
            <label htmlFor="confirm-code" className={labelStyles}>
              {hasApp && canEmail
                ? "Code from your app or email, or a backup code"
                : hasApp
                  ? "Code from your app, or a backup code"
                  : canEmail
                    ? "Code from your email, or a backup code"
                    : "Backup code"}
            </label>
            <input
              id="confirm-code"
              autoComplete="one-time-code"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              disabled={action.isPending}
              className={`${fieldStyles} mt-2`}
            />
            {canEmail && (
              <button
                type="button"
                className={`${buttonStyles.ghost} mt-2`}
                disabled={sendCode.isPending}
                onClick={() => sendCode.mutate()}
              >
                {emailed ? "Code sent. Email another" : "Email me a code"}
              </button>
            )}
            {passkeyUsable && (
              <button
                type="button"
                className={`${buttonStyles.ghost} mt-2`}
                disabled={action.isPending || needsPassword}
                onClick={() => action.mutate(true)}
              >
                Use a passkey instead
              </button>
            )}
          </div>
          {error && (
            <p role="alert" className={fieldErrorStyles}>
              {error}
            </p>
          )}
          <div className="mt-6 flex justify-end gap-3">
            <button type="button" className={buttonStyles.outline} onClick={() => close()}>
              Cancel
            </button>
            <button
              type="submit"
              className={buttonStyles.primary}
              disabled={action.isPending || needsPassword || code.trim() === ""}
            >
              {action.isPending ? "Working…" : submitLabel}
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
}

/** Turn on email codes: the password, then the code we email. */
function EmailSetupDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [password, setPassword] = useState("");
  const [sent, setSent] = useState(false);
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const afterChange = useAfterTwoFactorChange();

  const start = useMutation({
    mutationFn: () => twoFactorService.startEmail(password),
    onSuccess: () => {
      setSent(true);
      setPassword("");
      setError(null);
    },
    onError: (err) => setError(getErrorMessage(err)),
  });
  const enable = useMutation({
    mutationFn: () => twoFactorService.enableEmail(code.trim()),
    onSuccess: (changed) => {
      afterChange(changed);
      setError(null);
      if (changed.backupCodes?.length) {
        setCodes(changed.backupCodes);
      } else {
        toast.success("Email codes turned on", "Other devices were signed out.");
        reset();
        onClose();
      }
    },
    onError: (err) => {
      setError(getErrorMessage(err));
      setCode("");
    },
  });

  function reset() {
    setPassword("");
    setSent(false);
    setCode("");
    setCodes(null);
    setError(null);
  }
  const close = () => {
    if (start.isPending || enable.isPending) return;
    if (codes) toast.success("Email codes turned on", "Other devices were signed out.");
    reset();
    onClose();
  };

  return (
    <Modal
      open={open}
      onOpenChange={(next) => !next && close()}
      title={codes ? "Save your backup codes" : "Turn on email codes"}
      description={
        codes
          ? "Each works once, if you can't get to your email. They won't be shown again."
          : sent
            ? "We emailed you a 6-digit code. Enter it to turn email codes on."
            : "Confirm your password, and we'll email you a code."
      }
      width="sm"
    >
      {codes ? (
        <BackupCodes codes={codes} onDone={close} />
      ) : (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (sent) enable.mutate();
            else start.mutate();
          }}
          className="space-y-4"
        >
          {sent ? (
            <div>
              <label htmlFor="email-setup-code" className={labelStyles}>
                Code from the email
              </label>
              <input
                id="email-setup-code"
                autoComplete="one-time-code"
                inputMode="numeric"
                maxLength={6}
                value={code}
                onChange={(e) => setCode(e.target.value)}
                disabled={enable.isPending}
                className={`${fieldStyles} mt-2`}
              />
            </div>
          ) : (
            <div>
              <label htmlFor="email-setup-password" className={labelStyles}>
                Password
              </label>
              <input
                id="email-setup-password"
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={start.isPending}
                className={`${fieldStyles} mt-2`}
              />
            </div>
          )}
          {error && (
            <p role="alert" className={fieldErrorStyles}>
              {error}
            </p>
          )}
          <div className="mt-6 flex justify-end gap-3">
            <button type="button" className={buttonStyles.outline} onClick={close}>
              Cancel
            </button>
            {sent ? (
              <button
                type="submit"
                className={buttonStyles.primary}
                disabled={enable.isPending || code.trim().length !== 6}
              >
                {enable.isPending ? "Turning on…" : "Turn on"}
              </button>
            ) : (
              <button
                type="submit"
                className={buttonStyles.primary}
                disabled={start.isPending || password === ""}
              >
                {start.isPending ? "Sending…" : "Send code"}
              </button>
            )}
          </div>
        </form>
      )}
    </Modal>
  );
}
