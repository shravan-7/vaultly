"use client";

import { useState } from "react";
import { Controller, useForm, useWatch, type Control } from "react-hook-form";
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
import { useSecretVersions } from "@/lib/secrets/hooks";
import { useCreateShareLink } from "@/lib/shares/hooks";
import { SHARE_TTLS, type CreatedShareLink, type Secret, type ShareTTL } from "@/types";

/** Link passwords are 8–72 bytes: bcrypt reads at most 72 (ADR-036). */
const SHARE_PASSWORD_MIN = 8;
const SHARE_PASSWORD_MAX_BYTES = 72;

/** A custom expiry is 5 minutes to 30 days ahead (ADR-055); the form keeps clear of both edges so a slow clock can't tip it over. */
const CUSTOM_MIN_MINUTES = 10;
const CUSTOM_MAX_MINUTES = 30 * 24 * 60 - 10;

/** yyyy-mm-ddThh:mm in local time, for <input type="datetime-local">. */
function localInput(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

const inMinutes = (minutes: number) => new Date(Date.now() + minutes * 60_000);

const PRESET_MS: Record<ShareTTL, number> = {
  "1h": 3_600_000,
  "24h": 86_400_000,
  "7d": 604_800_000,
};

const summaryFormat = new Intl.DateTimeFormat("en-GB", {
  weekday: "short",
  day: "numeric",
  month: "short",
  hour: "2-digit",
  minute: "2-digit",
});

const schema = z
  .object({
    ttl: z.enum(["1h", "24h", "7d", "custom"] as const),
    customAt: z.string(),
    versionId: z.string(),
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
  })
  .superRefine((v, ctx) => {
    if (v.ttl !== "custom") return;
    const at = new Date(v.customAt).getTime();
    if (!v.customAt || Number.isNaN(at)) {
      ctx.addIssue({ code: "custom", path: ["customAt"], message: "Pick a date and time." });
    } else if (at < inMinutes(CUSTOM_MIN_MINUTES).getTime()) {
      ctx.addIssue({
        code: "custom",
        path: ["customAt"],
        message: "Pick a time at least 10 minutes from now.",
      });
    } else if (at > inMinutes(CUSTOM_MAX_MINUTES).getTime()) {
      ctx.addIssue({
        code: "custom",
        path: ["customAt"],
        message: "Links last at most 30 days.",
      });
    }
  });

type FormValues = z.infer<typeof schema>;

const DEFAULTS: FormValues = {
  ttl: "24h",
  customAt: "",
  versionId: "",
  views: "1",
  password: "",
  notifyOnView: false,
};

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
  const versions = useSecretVersions(vaultId, secret.id);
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

  const ttl = useWatch({ control, name: "ttl" });
  const versionId = useWatch({ control, name: "versionId" });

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

  const onSubmit = async (values: FormValues) => {
    try {
      setCreated(
        await create.mutateAsync({
          ...(values.ttl === "custom"
            ? { expiresAt: new Date(values.customAt).toISOString() }
            : { ttl: values.ttl }),
          versionId: values.versionId || undefined,
          maxViews: values.views ? Number(values.views) : undefined,
          password: values.password || undefined,
          notifyOnView: values.notifyOnView,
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
          : `Anyone with the link can open ${versionId ? "the version you pick" : `version ${secret.currentVersionNumber}`} without an account, within the limits you set. Every opening is logged.`
      }
    >
      {created ? (
        <div className="space-y-5">
          <div className="bg-card rounded-sm p-1.5">
            <div className="border-border-subtle flex items-center gap-2 rounded-sm border px-3 py-2.5">
              <code
                className="text-foreground min-w-0 flex-1 font-mono text-[12.5px] break-all tabular-nums"
                aria-label="Share link"
              >
                {url}
              </code>
              <button
                type="button"
                onClick={() => void copy()}
                aria-label="Copy link"
                className="text-muted-foreground hover:text-foreground hover:bg-card flex size-8 shrink-0 items-center justify-center rounded-sm transition-colors"
              >
                {copied ? (
                  <Check size={14} strokeWidth={2} />
                ) : (
                  <Copy size={14} strokeWidth={1.75} />
                )}
              </button>
            </div>
          </div>
          <dl className="text-muted-foreground grid grid-cols-3 gap-3 font-mono text-[12px] tabular-nums">
            <div>
              <dt className={labelStyles}>Expires</dt>
              <dd className="text-foreground mt-1">{formatDateTime(created.expiresAt)}</dd>
            </div>
            <div>
              <dt className={labelStyles}>Views</dt>
              <dd className="text-foreground mt-1">{created.maxViews ?? "unlimited"}</dd>
            </div>
            <div>
              <dt className={labelStyles}>Password</dt>
              <dd className="text-foreground mt-1">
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
                <div role="radiogroup" className="mt-2 grid grid-cols-4 gap-2">
                  {[...SHARE_TTLS, { value: "custom" as const, label: "Custom" }].map((t) => (
                    <button
                      key={t.value}
                      type="button"
                      role="radio"
                      aria-checked={field.value === t.value}
                      onClick={() => field.onChange(t.value)}
                      className={`h-10 rounded-sm border font-mono text-[12.5px] tabular-nums transition-colors ${
                        field.value === t.value
                          ? "border-foreground text-foreground bg-muted"
                          : "border-border text-muted-foreground hover:border-border"
                      }`}
                    >
                      {t.label}
                    </button>
                  ))}
                </div>
              )}
            />
          </fieldset>
          {ttl === "custom" && (
            <div>
              <label htmlFor="share-custom-at" className={labelStyles}>
                Expires at
              </label>
              <input
                id="share-custom-at"
                type="datetime-local"
                min={localInput(inMinutes(CUSTOM_MIN_MINUTES))}
                max={localInput(inMinutes(CUSTOM_MAX_MINUTES))}
                aria-invalid={errors.customAt ? true : undefined}
                aria-describedby={errors.customAt ? "share-custom-at-error" : undefined}
                {...register("customAt")}
                className={`${fieldStyles} mt-2`}
              />
              {errors.customAt && (
                <p id="share-custom-at-error" role="alert" className={fieldErrorStyles}>
                  {errors.customAt.message}
                </p>
              )}
            </div>
          )}
          <div>
            <label htmlFor="share-version" className={labelStyles}>
              Version
            </label>
            <select id="share-version" {...register("versionId")} className={`${fieldStyles} mt-2`}>
              <option value="">Current (v{secret.currentVersionNumber})</option>
              {(versions.data ?? [])
                .filter((v) => !v.isCurrent)
                .map((v) => (
                  <option key={v.id} value={v.id}>
                    v{v.versionNumber}
                    {v.versionLabel ? ` · ${v.versionLabel}` : ""}
                  </option>
                ))}
            </select>
          </div>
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
          <SummaryLine control={control} />
          <label className="flex items-start gap-3">
            <input
              type="checkbox"
              {...register("notifyOnView")}
              className="accent-foreground mt-0.5 size-4"
            />
            <span className="text-muted-foreground text-[13px] leading-snug">
              Email me when it&apos;s opened
              <span className="text-faint block text-[12px]">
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

/**
 * SummaryLine - the link in one line, e.g. "Expires Fri 12 Dec, 14:00 · 1
 * view · password". It lives inside the form so "now" is taken when the form
 * opens, not while the page is rendering.
 */
function SummaryLine({ control }: { control: Control<FormValues> }) {
  const [openedAt] = useState(() => Date.now());
  const [ttl, customAt, views, password, notifyOnView] = useWatch({
    control,
    name: ["ttl", "customAt", "views", "password", "notifyOnView"],
  });
  const expiry = ttl === "custom" ? new Date(customAt) : new Date(openedAt + PRESET_MS[ttl]);
  const summary = [
    Number.isNaN(expiry.getTime()) ? "Pick an expiry" : `Expires ${summaryFormat.format(expiry)}`,
    views === "" ? "unlimited views" : `${views} ${views === "1" ? "view" : "views"}`,
    password ? "password" : "no password",
    ...(notifyOnView ? ["email on open"] : []),
  ].join(" · ");
  return (
    <p className="text-muted-foreground font-mono text-[12px] tabular-nums" aria-live="polite">
      {summary}
    </p>
  );
}
