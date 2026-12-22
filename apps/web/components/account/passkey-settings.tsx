"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { LoadError } from "@/components/app/load-error";
import { Modal } from "@/components/app/modal";
import { toast } from "@/components/app/toast";
import { buttonStyles, fieldErrorStyles, fieldStyles, labelStyles } from "@/components/app/styles";
import { BackupCodes, useAfterTwoFactorChange } from "@/components/account/two-factor-settings";
import { getErrorMessage } from "@/lib/api-errors";
import { passkeysSupported } from "@/lib/auth/webauthn";
import { useLocationValue } from "@/lib/use-location";
import { passkeyService, type Passkey } from "@/services/passkeys";

const PASSKEYS_KEY = ["passkeys"] as const;

const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" });

/**
 * PasskeySettings - sign in with a fingerprint, face or device PIN (Slice
 * 12.2, API ADR-082)
 *
 * A passkey signs in by itself, and works as the second step after a
 * password. Adding or removing one asks to confirm it's you, and signs out
 * every other device. The first second factor brings backup codes.
 */
export function PasskeySettings() {
  const list = useQuery({ queryKey: PASSKEYS_KEY, queryFn: () => passkeyService.list() });
  const supported = useLocationValue(() => passkeysSupported());
  const [adding, setAdding] = useState(false);
  const [renaming, setRenaming] = useState<Passkey | null>(null);
  const [removing, setRemoving] = useState<Passkey | null>(null);

  if (list.isPending) {
    return <div className="bg-muted h-32 animate-pulse rounded-sm" aria-busy="true" />;
  }
  if (list.isError) {
    return <LoadError what="your passkeys" onRetry={() => void list.refetch()} />;
  }
  const { available, passkeys } = list.data;
  const canAdd = available && supported;

  return (
    <section aria-labelledby="passkeys" className="border-border rounded-sm border">
      <header className="border-border flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
        <div className="min-w-0 flex-1">
          <h2 id="passkeys" className="text-foreground text-[15px] font-semibold">
            Passkeys
          </h2>
          <p className="text-muted-foreground mt-0.5 text-[13px]">
            Sign in with your fingerprint, face or device PIN, with no password to type. They count
            as two-factor authentication.
          </p>
        </div>
        {canAdd && (
          <button type="button" className={buttonStyles.outline} onClick={() => setAdding(true)}>
            Add a passkey
          </button>
        )}
      </header>
      {passkeys.length === 0 ? (
        <p className="text-muted-foreground px-5 py-4 text-[13px]">
          {canAdd
            ? "You have no passkeys yet."
            : available
              ? "This browser can't use passkeys. Open Vaultly in another one, over HTTPS, to add one."
              : "Passkeys need Vaultly to be on a domain name, and this instance is on an IP address."}
        </p>
      ) : (
        <ul aria-label="Your passkeys" className="divide-border-subtle divide-y">
          {passkeys.map((p) => (
            <li key={p.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-4">
              <span className="min-w-0 flex-1">
                <span className="text-foreground block text-[14px] break-words">{p.name}</span>
                <span className="text-muted-foreground block text-[12.5px]">
                  Added {day(p.createdAt)} ·{" "}
                  {p.lastUsedAt ? `last used ${day(p.lastUsedAt)}` : "not used yet"}
                  {p.synced && " · synced between your devices"}
                </span>
                {p.needsPassword && (
                  <span className="text-muted-foreground mt-1 block text-[12.5px]">
                    Your password has changed. Sign in with it once, with this passkey as the second
                    step, and the passkey works on its own again.
                  </span>
                )}
              </span>
              <button
                type="button"
                className={buttonStyles.ghost}
                aria-label={`Rename ${p.name}`}
                onClick={() => setRenaming(p)}
              >
                Rename
              </button>
              <button
                type="button"
                className={buttonStyles.ghost}
                aria-label={`Remove ${p.name}`}
                onClick={() => setRemoving(p)}
              >
                Remove
              </button>
            </li>
          ))}
        </ul>
      )}
      <AddDialog open={adding} onClose={() => setAdding(false)} />
      {renaming && <RenameDialog passkey={renaming} onClose={() => setRenaming(null)} />}
      {removing && <RemoveDialog passkey={removing} onClose={() => setRemoving(null)} />}
    </section>
  );
}

function AddDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const queryClient = useQueryClient();
  const afterChange = useAfterTwoFactorChange();
  const [name, setName] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const add = useMutation({
    mutationFn: () => passkeyService.add(name.trim()),
    onSuccess: (changed) => {
      afterChange(changed);
      void queryClient.invalidateQueries({ queryKey: PASSKEYS_KEY });
      if (changed.backupCodes?.length) setCodes(changed.backupCodes);
      else finish();
    },
  });

  function finish() {
    toast.success("Passkey added", "Other devices were signed out.");
    reset();
  }
  function reset() {
    setName("");
    setCodes(null);
    add.reset();
    onClose();
  }

  return (
    <Modal
      open={open}
      onOpenChange={(next) => {
        if (next || add.isPending) return;
        if (codes) finish();
        else reset();
      }}
      title={codes ? "Save your backup codes" : "Add a passkey"}
      description={
        codes
          ? "Each works once after your password, if you lose your passkey. They won't be shown again."
          : "Your browser will ask where to keep it: this device, your phone, a password manager or a security key."
      }
      width="sm"
    >
      {codes ? (
        <BackupCodes codes={codes} onDone={finish} />
      ) : (
        <NameForm
          label="Name (optional)"
          placeholder="Work laptop"
          name={name}
          onName={setName}
          busy={add.isPending}
          error={add.isError ? getErrorMessage(add.error) : null}
          submitLabel={add.isPending ? "Waiting for your passkey…" : "Continue"}
          onSubmit={() => add.mutate()}
          onCancel={reset}
        />
      )}
    </Modal>
  );
}

function RenameDialog({ passkey, onClose }: { passkey: Passkey; onClose: () => void }) {
  const queryClient = useQueryClient();
  const [name, setName] = useState(passkey.name);
  const rename = useMutation({
    mutationFn: () => passkeyService.rename(passkey.id, name.trim()),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: PASSKEYS_KEY });
      onClose();
    },
  });
  return (
    <Modal
      open
      onOpenChange={(next) => !next && !rename.isPending && onClose()}
      title="Rename passkey"
      width="sm"
    >
      <NameForm
        label="Name"
        name={name}
        onName={setName}
        busy={rename.isPending}
        required
        error={rename.isError ? getErrorMessage(rename.error) : null}
        submitLabel={rename.isPending ? "Saving…" : "Save"}
        onSubmit={() => rename.mutate()}
        onCancel={onClose}
      />
    </Modal>
  );
}

function NameForm({
  label,
  placeholder,
  name,
  onName,
  busy,
  required,
  error,
  submitLabel,
  onSubmit,
  onCancel,
}: {
  label: string;
  placeholder?: string;
  name: string;
  onName: (name: string) => void;
  busy: boolean;
  required?: boolean;
  error: string | null;
  submitLabel: string;
  onSubmit: () => void;
  onCancel: () => void;
}) {
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        onSubmit();
      }}
      className="space-y-4"
    >
      <div>
        <label htmlFor="passkey-name" className={labelStyles}>
          {label}
        </label>
        <input
          id="passkey-name"
          autoComplete="off"
          autoFocus
          maxLength={64}
          placeholder={placeholder}
          value={name}
          onChange={(e) => onName(e.target.value)}
          disabled={busy}
          className={`${fieldStyles} mt-2`}
        />
      </div>
      {error && (
        <p role="alert" className={fieldErrorStyles}>
          {error}
        </p>
      )}
      <div className="mt-6 flex justify-end gap-3">
        <button type="button" className={buttonStyles.outline} onClick={onCancel} disabled={busy}>
          Cancel
        </button>
        <button
          type="submit"
          className={buttonStyles.primary}
          disabled={busy || (required && name.trim() === "")}
        >
          {submitLabel}
        </button>
      </div>
    </form>
  );
}

function RemoveDialog({ passkey, onClose }: { passkey: Passkey; onClose: () => void }) {
  const queryClient = useQueryClient();
  const afterChange = useAfterTwoFactorChange();
  const remove = useMutation({
    mutationFn: () => passkeyService.remove(passkey.id),
    onSuccess: (changed) => {
      afterChange(changed);
      void queryClient.invalidateQueries({ queryKey: PASSKEYS_KEY });
      toast.success("Passkey removed", "Other devices were signed out.");
      onClose();
    },
  });
  return (
    <Modal
      open
      onOpenChange={(next) => !next && !remove.isPending && onClose()}
      title={`Remove ${passkey.name}?`}
      description="It stops signing in to Vaultly, and every other device is signed out. Your device or password manager may keep offering it until you delete it there too."
      width="sm"
    >
      {remove.isError && (
        <p role="alert" className={fieldErrorStyles}>
          {getErrorMessage(remove.error)}
        </p>
      )}
      <div className="mt-6 flex justify-end gap-3">
        <button
          type="button"
          className={buttonStyles.outline}
          onClick={onClose}
          disabled={remove.isPending}
        >
          Cancel
        </button>
        <button
          type="button"
          className={buttonStyles.primary}
          onClick={() => remove.mutate()}
          disabled={remove.isPending}
        >
          {remove.isPending ? "Removing…" : "Remove passkey"}
        </button>
      </div>
    </Modal>
  );
}
