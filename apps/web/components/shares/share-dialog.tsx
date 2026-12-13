"use client";

import { useState } from "react";
import { Controller, useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Check, Copy } from "lucide-react";
import {
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/format";
import { useCreateShareLink } from "@/lib/shares/hooks";
import { SHARE_TTLS, type CreatedShareLink, type Secret, type ShareTTL } from "@/types";

/** Link passwords are 8–72 bytes: bcrypt reads at most 72 (ADR-036). */
const SHARE_PASSWORD_MIN = 8;
const SHARE_PASSWORD_MAX_BYTES = 72;

const schema = z.object({
  ttl: z.enum(["1h", "24h", "7d"] as const satisfies readonly ShareTTL[]),
  views: z.string(),
  notifyOnView: z.boolean(),
  password: z
    .string()
    .refine(
      (p) => p === "" || p.length >= SHARE_PASSWORD_MIN,
      `Use at least ${SHARE_PASSWORD_MIN} characters, or leave the password empty.`,
    )
    .refine(
      (p) => new TextEncoder().encode(p).length <= SHARE_PASSWORD_MAX_BYTES,
      "That password is too long.",
    ),
});

type FormValues = z.infer<typeof schema>;

const DEFAULTS: FormValues = { ttl: "24h", views: "1", password: "", notifyOnView: false };

const VIEW_OPTIONS = [
  { value: "", label: "Unlimited" },
  { value: "1", label: "1 view (single use)" },
  { value: "3", label: "3 views" },
  { value: "5", label: "5 views" },
  { value: "10", label: "10 views" },
];

/**
 * ShareDialog - make a link that opens one version of this secret for
 * someone without a Vaultly account
 *
 * Lifetime, a view limit, and an optional password (sent separately). The
 * link is shown once: only its hash is stored, so it can't be recovered.
 */
export function ShareDialog({
  vaultId,
  secret,
  open,
  onOpenChange,
}: {
  vaultId: string;
  secret: Secret;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const create = useCreateShareLink(vaultId, secret.id);
  const [created, setCreated] = useState<CreatedShareLink | null>(null);
  const [copied, setCopied] = useState(false);
  const {
    register,
    control,
    handleSubmit,
    reset,
    setError,
    formState: { errors },
  } = useForm<FormValues>({ resolver: zodResolver(schema), defaultValues: DEFAULTS });

  const close = (next: boolean) => {
    if (create.isPending) return;
    if (!next) {
      reset(DEFAULTS);
      setCreated(null);
      setCopied(false);
    }
    onOpenChange(next);
  };

  const url = created ? `${window.location.origin}${created.path}` : "";

  const onSubmit = async ({ ttl, views, password, notifyOnView }: FormValues) => {
    try {
      setCreated(
        await create.mutateAsync({
          ttl,
          maxViews: views ? Number(views) : undefined,
          password: password || undefined,
          notifyOnView,
        }),
      );
    } catch (err) {
      setError("root.server", { message: getErrorMessage(err) });
    }
  };

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
    } catch {
      toast.error("Couldn't copy", "Select the link and copy it by hand.");
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={close}
      title={created ? "Share link ready" : `Share ${secret.label}`}
      description={
        created
          ? "Copy it now: it won't be shown again. Send any password separately."
          : `Anyone with the link can open version ${secret.currentVersionNumber} without an account, within the limits you set. Every opening is logged.`
      }
    >
      {created ? (
        <div className="space-y-5">
          <div className="env-cream-field rounded-sm p-1.5">
            <div className="border-env-cream-line flex items-center gap-2 rounded-sm border px-3 py-2.5">
              <code
                className="env-num text-env-ink min-w-0 flex-1 text-[12.5px] break-all"
                aria-label="Share link"
              >
                {url}
              </code>
              <button
                type="button"
                onClick={() => void copy()}
                aria-label="Copy link"
                className="text-env-ink-mid hover:text-env-ink hover:bg-env-cream-2 flex size-8 shrink-0 items-center justify-center rounded-sm transition-colors"
              >
                {copied ? (
                  <Check size={14} strokeWidth={2} />
                ) : (
                  <Copy size={14} strokeWidth={1.75} />
                )}
              </button>
            </div>
          </div>
          <dl className="env-num text-env-cream-mid grid grid-cols-3 gap-3 text-[12px]">
            <div>
              <dt className={labelStyles}>Expires</dt>
              <dd className="text-env-cream-strong mt-1">{formatDateTime(created.expiresAt)}</dd>
            </div>
            <div>
              <dt className={labelStyles}>Views</dt>
              <dd className="text-env-cream-strong mt-1">{created.maxViews ?? "unlimited"}</dd>
            </div>
            <div>
              <dt className={labelStyles}>Password</dt>
              <dd className="text-env-cream-strong mt-1">
                {created.passwordProtected ? "required" : "none"}
              </dd>
            </div>
          </dl>
          <div className="flex justify-end">
            <button type="button" className={buttonStyles.primary} onClick={() => close(false)}>
              Done
            </button>
          </div>
        </div>
      ) : (
        <form className="space-y-5" noValidate onSubmit={handleSubmit(onSubmit)}>
          <fieldset>
            <legend className={labelStyles}>Expires after</legend>
            <Controller
              control={control}
              name="ttl"
              render={({ field }) => (
                <div role="radiogroup" className="mt-2 grid grid-cols-3 gap-2">
                  {SHARE_TTLS.map((t) => (
                    <button
                      key={t.value}
                      type="button"
                      role="radio"
                      aria-checked={field.value === t.value}
                      onClick={() => field.onChange(t.value)}
                      className={`env-num h-10 rounded-sm border text-[12.5px] transition-colors ${
                        field.value === t.value
                          ? "border-env-cream text-env-cream bg-env-cream-faint"
                          : "border-env-line text-env-cream-mid hover:border-env-cream-dim"
                      }`}
                    >
                      {t.label}
                    </button>
                  ))}
                </div>
              )}
            />
          </fieldset>
          <div>
            <label htmlFor="share-views" className={labelStyles}>
              View limit
            </label>
            <select id="share-views" {...register("views")} className={`${fieldStyles} mt-2`}>
              {VIEW_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label htmlFor="share-password" className={labelStyles}>
              Password <span className="tracking-normal normal-case">(optional)</span>
            </label>
            <input
              id="share-password"
              type="password"
              autoComplete="new-password"
              maxLength={SHARE_PASSWORD_MAX_BYTES}
              aria-invalid={errors.password ? true : undefined}
              aria-describedby={errors.password ? "share-password-error" : undefined}
              {...register("password")}
              className={`${fieldStyles} mt-2`}
              placeholder={`At least ${SHARE_PASSWORD_MIN} characters`}
            />
            {errors.password && (
              <p id="share-password-error" role="alert" className={fieldErrorStyles}>
                {errors.password.message}
              </p>
            )}
          </div>
          <label className="flex items-start gap-3">
            <input
              type="checkbox"
              {...register("notifyOnView")}
              className="accent-env-cream mt-0.5 size-4"
            />
            <span className="text-env-cream-mid text-[13px] leading-snug">
              Email me when it&apos;s opened
              <span className="text-env-cream-dim block text-[12px]">
                At most one email every 5 minutes per link. It never contains the secret or the
                link.
              </span>
            </span>
          </label>
          {errors.root?.server && (
            <p role="alert" className={fieldErrorStyles}>
              {errors.root.server.message}
            </p>
          )}
          <div className="flex justify-end gap-3">
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={() => close(false)}
              disabled={create.isPending}
            >
              Cancel
            </button>
            <button type="submit" className={buttonStyles.primary} disabled={create.isPending}>
              {create.isPending ? "Creating…" : "Create link"}
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
}
