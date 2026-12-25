"use client";

import { useState } from "react";
import { useForm } from "react-hook-form";
import { Inbox } from "lucide-react";
import { Modal, buttonStyles, fieldErrorStyles, fieldStyles, labelStyles } from "@/components/app";
import { CopyButton } from "@/components/app/copy-button";
import { VaultSelect } from "@/components/vaults/vault-select";
import { getErrorMessage } from "@/lib/api-errors";
import { SECRET_TYPES } from "@/lib/secrets/types";
import { useShareLinksEnabled } from "@/lib/shares/hooks";
import { useAskForSecret } from "@/lib/shares/request-hooks";
import type { SecretRequestInput } from "@/services/secret-requests";
import { SECRET_LABEL_MAX, SHARE_TTLS, type Vault } from "@/types";

const MESSAGE_MAX = 500;

/** Opens the dialog; nothing where links without an account are turned off. */
export function AskSecretButton({
  vault,
  label = "Ask for one",
}: {
  /** Where the secret goes; the dialog asks when there's none. */
  vault?: Vault;
  label?: string;
}) {
  const [open, setOpen] = useState(false);
  if (!useShareLinksEnabled()) return null;
  return (
    <>
      <button type="button" className={buttonStyles.outline} onClick={() => setOpen(true)}>
        <Inbox size={17} strokeWidth={1.75} aria-hidden="true" />
        {label}
      </button>
      {open && <AskSecretDialog vault={vault} onClose={() => setOpen(false)} />}
    </>
  );
}

/** AskSecretDialog - a link for someone without an account to send a secret here (ADR-092). */
export function AskSecretDialog({
  vault,
  onClose,
}: {
  vault?: Vault | undefined;
  onClose: () => void;
}) {
  const ask = useAskForSecret();
  const [path, setPath] = useState<string | null>(null);
  const {
    register,
    setValue,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<SecretRequestInput & { vaultId: string }>({
    defaultValues: {
      vaultId: vault?.id ?? "",
      type: "password",
      label: "",
      message: "",
      ttl: "24h",
    },
  });
  const url = path ? `${window.location.origin}${path}` : "";

  const onSubmit = async ({ vaultId, ...values }: SecretRequestInput & { vaultId: string }) => {
    try {
      setPath(await ask.mutateAsync({ vaultId, input: { ...values, label: values.label.trim() } }));
    } catch (err) {
      setError("root.server", { message: getErrorMessage(err) });
    }
  };

  return (
    <Modal
      open
      onOpenChange={(open) => !open && onClose()}
      holdOpen={path !== null}
      title={path ? "Link ready" : "Ask for a secret"}
      description={
        path
          ? "Send it to whoever has the secret. Copy it now: it won't be shown again."
          : `Make a link someone can use, once, to put a secret in ${vault?.name ?? "a vault"}. They don't need an account, and see nothing in the vault.`
      }
    >
      {path ? (
        <div className="space-y-5">
          <div className="border-border-subtle flex items-center gap-2 rounded-sm border px-3 py-2.5">
            <code
              className="text-foreground min-w-0 flex-1 font-mono text-sm break-all"
              aria-label="Link"
            >
              {url}
            </code>
            <CopyButton value={url} what="link" />
          </div>
          <p className="text-muted-foreground text-sm">
            We&apos;ll tell you when the secret comes. Until then the link is under Share links.
          </p>
          <div className="flex justify-end">
            <button type="button" className={buttonStyles.primary} onClick={onClose}>
              Done
            </button>
          </div>
        </div>
      ) : (
        <form className="space-y-5" noValidate onSubmit={handleSubmit(onSubmit)}>
          <div>
            <label htmlFor="ask-label" className={labelStyles}>
              What do you need?
            </label>
            <input
              id="ask-label"
              autoFocus
              autoComplete="off"
              maxLength={SECRET_LABEL_MAX}
              placeholder="Stripe live key"
              aria-invalid={errors.label ? true : undefined}
              aria-describedby={errors.label ? "ask-label-error" : "ask-label-hint"}
              className={`${fieldStyles} mt-2`}
              {...register("label", {
                validate: (v) => v.trim() !== "" || "Say what you need",
              })}
            />
            {errors.label ? (
              <p id="ask-label-error" role="alert" className={fieldErrorStyles}>
                {errors.label.message}
              </p>
            ) : (
              <p id="ask-label-hint" className="text-muted-foreground mt-1.5 text-sm">
                They see this, and the secret gets it as its label.
              </p>
            )}
          </div>
          {!vault && (
            <VaultSelect
              id="ask-vault"
              error={errors.vaultId?.message}
              registration={register("vaultId", { required: "Choose a vault" })}
              choose={(id) => setValue("vaultId", id)}
            />
          )}
          <div className="grid gap-5 sm:grid-cols-2">
            <div>
              <label htmlFor="ask-type" className={labelStyles}>
                Type
              </label>
              <select id="ask-type" className={`${fieldStyles} mt-2`} {...register("type")}>
                {SECRET_TYPES.map((t) => (
                  <option key={t.type} value={t.type}>
                    {t.label}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="ask-ttl" className={labelStyles}>
                Link works for
              </label>
              <select id="ask-ttl" className={`${fieldStyles} mt-2`} {...register("ttl")}>
                {SHARE_TTLS.map((t) => (
                  <option key={t.value} value={t.value}>
                    {t.label}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <div>
            <label htmlFor="ask-message" className={labelStyles}>
              Message <span className="tracking-normal normal-case">(optional)</span>
            </label>
            <textarea
              id="ask-message"
              rows={3}
              maxLength={MESSAGE_MAX}
              className={`${fieldStyles} mt-2 resize-y`}
              {...register("message")}
            />
          </div>
          {errors.root?.server && (
            <p role="alert" className={fieldErrorStyles}>
              {errors.root.server.message}
            </p>
          )}
          <div className="flex justify-end gap-3">
            <button type="button" className={buttonStyles.outline} onClick={onClose}>
              Cancel
            </button>
            <button type="submit" className={buttonStyles.primary} disabled={isSubmitting}>
              {isSubmitting ? "Making…" : "Make link"}
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
}
