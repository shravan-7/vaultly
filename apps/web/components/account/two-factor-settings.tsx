"use client";

import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import QRCode from "qrcode";
import { Copy, Download, ShieldCheck, ShieldOff } from "lucide-react";
import { LoadError } from "@/components/app/load-error";
import { Modal } from "@/components/app/modal";
import { toast } from "@/components/app/toast";
import { buttonStyles, fieldErrorStyles, fieldStyles, labelStyles } from "@/components/app/styles";
import { adoptSession } from "@/lib/auth";
import { getErrorMessage } from "@/lib/api-errors";
import { twoFactorService, type TOTPSetup, type TwoFactorChanged } from "@/services/two-factor";

const STATUS_KEY = ["two-factor"] as const;

/**
 * TwoFactorSettings - an authenticator app as a second sign-in step
 * (Slice 4.2)
 *
 * Off: set it up (password, then scan the QR code and confirm a code, then
 * save the backup codes, shown once). On: make new backup codes, or turn it
 * off (password and a code). Turning it on or off signs out every other
 * device; this one carries on with the session the API hands back.
 */
export function TwoFactorSettings() {
  const status = useQuery({ queryKey: STATUS_KEY, queryFn: () => twoFactorService.status() });
  const [dialog, setDialog] = useState<"setup" | "disable" | "regenerate" | null>(null);

  if (status.isPending) {
    return <div className="bg-env-cream-faint h-40 animate-pulse rounded-sm" aria-busy="true" />;
  }
  if (status.isError) {
    return <LoadError what="your two-factor settings" onRetry={() => void status.refetch()} />;
  }
  const on = status.data.totpEnabled;

  return (
    <section aria-labelledby="two-factor" className="border-env-line rounded-sm border">
      <header className="border-env-line flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
        <div>
          <h2 id="two-factor" className="text-env-cream text-[15px] font-semibold">
            Two-factor authentication
          </h2>
          <p className="text-env-cream-mid mt-0.5 text-[13px]">
            A code from an authenticator app, asked for after your password.
          </p>
        </div>
        <span
          className={`env-num inline-flex items-center gap-1.5 rounded-sm border px-2 py-0.5 text-[11.5px] ${
            on
              ? "border-env-indigo-line text-env-indigo-bright"
              : "border-env-line text-env-cream-mid"
          }`}
        >
          {on ? (
            <ShieldCheck size={13} strokeWidth={1.75} aria-hidden="true" />
          ) : (
            <ShieldOff size={13} strokeWidth={1.75} aria-hidden="true" />
          )}
          {on ? "On" : "Off"}
        </span>
      </header>
      <div className="flex flex-wrap items-center gap-3 p-5">
        {on ? (
          <>
            <p className="text-env-cream-mid min-w-0 flex-1 text-[13px]">
              {status.data.backupCodesLeft} of 10 backup codes left.
            </p>
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={() => setDialog("regenerate")}
            >
              New backup codes
            </button>
            <button
              type="button"
              className={buttonStyles.ghost}
              onClick={() => setDialog("disable")}
            >
              Turn off
            </button>
          </>
        ) : (
          <button type="button" className={buttonStyles.primary} onClick={() => setDialog("setup")}>
            Set up authenticator app
          </button>
        )}
      </div>
      <SetupDialog open={dialog === "setup"} onClose={() => setDialog(null)} />
      <ConfirmCodeDialog
        open={dialog === "regenerate"}
        onClose={() => setDialog(null)}
        title="New backup codes"
        description="Your current backup codes stop working. Confirm with your password and a code."
        submitLabel="Make new codes"
        run={(password, code) => twoFactorService.regenerate(password, code)}
      />
      <ConfirmCodeDialog
        open={dialog === "disable"}
        onClose={() => setDialog(null)}
        title="Turn off two-factor authentication?"
        description="Signing in will need only your password, and every other device is signed out. Confirm with your password and a code."
        submitLabel="Turn off"
        run={(password, code) => twoFactorService.disable(password, code)}
      />
    </section>
  );
}

/** Adopt the session a change handed back, and refresh the status. */
function useAfterChange() {
  const queryClient = useQueryClient();
  return (changed: TwoFactorChanged) => {
    if (changed.session) adoptSession(changed.session.accessToken, changed.session.user);
    void queryClient.invalidateQueries({ queryKey: STATUS_KEY });
  };
}

function SetupDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [password, setPassword] = useState("");
  const [setup, setSetup] = useState<TOTPSetup | null>(null);
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const afterChange = useAfterChange();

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
      setCodes(changed.backupCodes ?? []);
      setError(null);
    },
    onError: (err) => {
      setError(getErrorMessage(err));
      setCode("");
    },
  });

  const close = () => {
    if (start.isPending || enable.isPending) return;
    if (codes) toast.success("Two-factor authentication is on", "Other devices were signed out.");
    setPassword("");
    setSetup(null);
    setCode("");
    setCodes(null);
    setError(null);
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
              className="env-num text-env-cream-strong mt-1.5 block text-[12.5px] break-all"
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
        <div className="bg-env-cream-faint size-48 animate-pulse rounded-sm" aria-busy="true" />
      )}
    </div>
  );
}

function BackupCodes({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  const text = codes.join("\n");
  return (
    <div className="space-y-4">
      <ul
        aria-label="Backup codes"
        className="border-env-line grid grid-cols-2 gap-2 rounded-sm border p-4"
      >
        {codes.map((c) => (
          <li key={c} className="env-num text-env-cream-strong text-[13px]">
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
  title,
  description,
  submitLabel,
  run,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  description: string;
  submitLabel: string;
  run: (password: string, code: string) => Promise<TwoFactorChanged>;
}) {
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const afterChange = useAfterChange();
  const action = useMutation({
    mutationFn: () => run(password, code.trim()),
    onSuccess: (changed) => {
      afterChange(changed);
      if (changed.backupCodes?.length) {
        setCodes(changed.backupCodes);
      } else {
        toast.success("Two-factor authentication is off", "Other devices were signed out.");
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
            action.mutate();
          }}
          className="space-y-4"
        >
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
          <div>
            <label htmlFor="confirm-code" className={labelStyles}>
              Code from your app, or a backup code
            </label>
            <input
              id="confirm-code"
              autoComplete="one-time-code"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              disabled={action.isPending}
              className={`${fieldStyles} mt-2`}
            />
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
              disabled={action.isPending || password === "" || code.trim() === ""}
            >
              {action.isPending ? "Working…" : submitLabel}
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
}
