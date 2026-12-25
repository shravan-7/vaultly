"use client";

import { useController, useForm, useWatch, type Control } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "@/lib/zod";
import {
  buttonStyles,
  fieldErrorStyles,
  codeFieldStyles,
  fieldStyles,
  labelStyles,
} from "@/components/app";
import { actionLabel } from "@/components/audit/describe";
import { getErrorField, getErrorMessage } from "@/lib/api-errors";
import { AUDIT_ACTIONS } from "@/types";
import { WEBHOOK_FORMATS } from "@/lib/webhooks/describe";
import type { WebhookFormat, WebhookInput } from "@/services/webhooks";

const NAME_MAX = 100;

const schema = (urlRequired: boolean) =>
  z.object({
    name: z
      .string()
      .trim()
      .min(1, "Name is required")
      .max(NAME_MAX, `Name must be at most ${NAME_MAX} characters`),
    format: z.enum(["json", "slack", "discord", "teams"]),
    // Which schemes and addresses are allowed is the server's to say.
    url: z
      .string()
      .trim()
      .refine((v) => (v === "" ? !urlRequired : URL.canParse(v)), "Enter the full URL"),
    events: z.array(z.string()).min(1, "Choose at least one event"),
  });

/**
 * WebhookForm - name, URL and events, for a new webhook or to change one
 * (Slice 10.2). When changing, the URL is left blank to keep it: it can't
 * be shown, being a credential for many receivers.
 */
export function WebhookForm({
  initial,
  submitLabel,
  onSubmit,
  onCancel,
}: {
  /** What's being changed; without it, a new webhook. */
  initial?: { name: string; format: WebhookFormat; host: string; events: string[] };
  submitLabel: string;
  onSubmit: (values: WebhookInput) => Promise<void>;
  onCancel: () => void;
}) {
  const {
    register,
    handleSubmit,
    setError,
    control,
    formState: { errors, isSubmitting },
  } = useForm<WebhookInput>({
    resolver: zodResolver(schema(!initial)),
    defaultValues: {
      name: initial?.name ?? "",
      format: initial?.format ?? "json",
      url: "",
      events: initial?.events ?? [],
    },
  });

  const format = WEBHOOK_FORMATS[useWatch({ control, name: "format" })];

  const submit = async (values: WebhookInput) => {
    try {
      await onSubmit(values);
    } catch (err) {
      const field = getErrorField(err);
      setError(field === "name" || field === "url" || field === "events" ? field : "root", {
        message: getErrorMessage(err),
      });
    }
  };

  return (
    <form onSubmit={handleSubmit(submit)} noValidate className="space-y-5">
      <div>
        <label htmlFor="webhook-name" className={labelStyles}>
          Name
        </label>
        <input
          id="webhook-name"
          autoComplete="off"
          autoFocus
          maxLength={NAME_MAX}
          placeholder="Deploy bot"
          aria-invalid={errors.name ? true : undefined}
          aria-describedby={errors.name ? "webhook-name-error" : undefined}
          {...register("name")}
          className={`${fieldStyles} mt-2`}
        />
        {errors.name && (
          <p id="webhook-name-error" role="alert" className={fieldErrorStyles}>
            {errors.name.message}
          </p>
        )}
      </div>
      {!initial && (
        <div>
          <label htmlFor="webhook-format" className={labelStyles}>
            Sent as
          </label>
          <select
            id="webhook-format"
            aria-describedby="webhook-format-hint"
            {...register("format")}
            className={`${fieldStyles} mt-2`}
          >
            {Object.entries(WEBHOOK_FORMATS).map(([value, { label }]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
          <p
            id="webhook-format-hint"
            className="text-muted-foreground mt-2 text-[13px] leading-relaxed"
          >
            {format.hint}
          </p>
        </div>
      )}
      <div>
        <label htmlFor="webhook-url" className={labelStyles}>
          URL
        </label>
        <input
          id="webhook-url"
          type="url"
          autoComplete="off"
          spellCheck={false}
          placeholder={initial ? `Unchanged (${initial.host})` : format.placeholder}
          aria-invalid={errors.url ? true : undefined}
          aria-describedby={errors.url ? "webhook-url-error" : undefined}
          {...register("url")}
          className={`${codeFieldStyles} mt-2`}
        />
        {errors.url && (
          <p id="webhook-url-error" role="alert" className={fieldErrorStyles}>
            {errors.url.message}
          </p>
        )}
      </div>
      <EventPicker control={control} error={errors.events?.message} />
      {errors.root && (
        <p role="alert" className={fieldErrorStyles}>
          {errors.root.message}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <button
          type="button"
          className={buttonStyles.ghost}
          onClick={onCancel}
          disabled={isSubmitting}
        >
          Cancel
        </button>
        <button type="submit" className={buttonStyles.primary} disabled={isSubmitting}>
          {isSubmitting ? "Saving…" : submitLabel}
        </button>
      </div>
    </form>
  );
}

function EventPicker({
  control,
  error,
}: {
  control: Control<WebhookInput>;
  error: string | undefined;
}) {
  const { field } = useController({ control, name: "events" });
  const chosen = new Set(field.value);
  const set = (actions: string[], on: boolean) => {
    const next = new Set(chosen);
    for (const a of actions) {
      if (on) next.add(a);
      else next.delete(a);
    }
    field.onChange([...next]);
  };

  return (
    <fieldset aria-describedby={error ? "webhook-events-error" : undefined}>
      <legend className={labelStyles}>Events</legend>
      <div className="border-border bg-card mt-2 max-h-64 space-y-4 overflow-y-auto rounded-xl border p-4">
        {AUDIT_ACTIONS.map(({ group, actions }) => {
          const count = actions.filter((a) => chosen.has(a)).length;
          return (
            <div key={group} role="group" aria-label={group}>
              <label className="text-foreground flex items-center gap-2.5 text-[13px] font-semibold">
                <input
                  type="checkbox"
                  className="accent-sage size-4 shrink-0"
                  checked={count === actions.length}
                  ref={(el) => {
                    if (el) el.indeterminate = count > 0 && count < actions.length;
                  }}
                  onChange={(e) => set(actions, e.target.checked)}
                />
                {group}
              </label>
              <div className="mt-2 grid gap-x-4 gap-y-1.5 pl-6 sm:grid-cols-2">
                {actions.map((a) => (
                  <label
                    key={a}
                    className="text-muted-foreground flex items-center gap-2.5 text-[13px]"
                  >
                    <input
                      type="checkbox"
                      className="accent-sage size-4 shrink-0"
                      checked={chosen.has(a)}
                      onChange={(e) => set([a], e.target.checked)}
                    />
                    {actionLabel(a)}
                  </label>
                ))}
              </div>
            </div>
          );
        })}
      </div>
      {error && (
        <p id="webhook-events-error" role="alert" className={fieldErrorStyles}>
          {error}
        </p>
      )}
    </fieldset>
  );
}
