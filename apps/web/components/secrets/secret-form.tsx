"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Controller, useForm, useWatch } from "react-hook-form";
import { ArrowLeft, Eye, EyeOff, WandSparkles } from "lucide-react";
import {
  ConfirmDialog,
  PageHeader,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { generateSecretValue } from "@/lib/secrets/generate";
import { getErrorMessage } from "@/lib/api-errors";
import { endOfLocalDay, toDateInput, todayDateInput } from "@/lib/format";
import { useCreateSecret, useUpdateSecret, useWorkspaceTags } from "@/lib/secrets/hooks";
import { SECRET_TYPES, secretTypeSpec, type SecretFieldSpec } from "@/lib/secrets/types";
import {
  ENVIRONMENT_TAGS,
  SECRET_DESCRIPTION_MAX,
  SECRET_LABEL_MAX,
  type EnvironmentTag,
  type Secret,
  type SecretType,
  type Vault,
} from "@/types";
import { TagInput } from "./tag-input";

interface FormValues {
  label: string;
  description: string;
  environmentTag: EnvironmentTag;
  tags: string[];
  /** yyyy-mm-dd, or "" for no expiry. */
  expiresOn: string;
  fields: Record<string, string>;
}

/**
 * SecretForm - create a secret (pick a type, then fill it) or edit one
 *
 * Editing starts from the revealed values; saving changed values creates a
 * new version on the server, while metadata-only edits don't.
 */
export function SecretForm({
  vault,
  secret,
}: {
  vault: Vault;
  /** The secret to edit, revealed (fields present). Absent = create. */
  secret?: Secret;
}) {
  const router = useRouter();
  const [type, setType] = useState<SecretType | null>(secret?.type ?? null);
  const [dirty, setDirty] = useState(false);
  const [confirmingDiscard, setConfirmingDiscard] = useState(false);
  const backHref = secret ? `/vaults/${vault.id}/secrets/${secret.id}` : `/vaults/${vault.id}`;
  const onDirtyChange = useCallback(setDirty, []);

  // Leaving with unsaved values loses them — the browser gets its say on
  // refresh and close; in-app paths get the dialog below.
  useEffect(() => {
    const warn = (event: BeforeUnloadEvent) => {
      if (!dirty) return;
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  const leave = async () => {
    router.push(backHref);
  };

  return (
    <div className="mx-auto max-w-3xl">
      <Link
        href={backHref}
        onClick={(event) => {
          if (dirty) {
            event.preventDefault();
            setConfirmingDiscard(true);
          }
        }}
        className="text-muted-foreground hover:text-foreground mb-6 inline-flex items-center gap-1.5 text-[13px] transition-colors"
      >
        <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
        {secret ? secret.label : vault.name}
      </Link>
      {type ? (
        <SecretFields
          vault={vault}
          type={type}
          secret={secret}
          onChangeType={secret ? undefined : () => setType(null)}
          onDirtyChange={onDirtyChange}
          onRequestClose={() => (dirty ? setConfirmingDiscard(true) : router.back())}
        />
      ) : (
        <TypePicker onPick={setType} vaultName={vault.name} />
      )}
      <ConfirmDialog
        open={confirmingDiscard}
        onOpenChange={setConfirmingDiscard}
        title="Discard your changes?"
        description="The form has unsaved values. Leaving now loses them — the secret keeps what it already holds."
        confirmLabel="Discard changes"
        onConfirm={leave}
      />
    </div>
  );
}

function TypePicker({
  onPick,
  vaultName,
}: {
  onPick: (type: SecretType) => void;
  vaultName: string;
}) {
  return (
    <>
      <PageHeader
        title="New secret"
        description={`What are you storing in ${vaultName}? Each type has its own fields.`}
      />
      <div className="mt-8 grid gap-3 sm:grid-cols-2" role="list">
        {SECRET_TYPES.map(({ type, label, description, icon: Icon }) => (
          <button
            key={type}
            type="button"
            role="listitem"
            onClick={() => onPick(type)}
            className="border-border hover:border-border hover:bg-muted flex items-start gap-4 rounded-sm border p-4 text-left transition-colors"
          >
            <span
              aria-hidden="true"
              className="border-border text-muted-foreground flex size-9 shrink-0 items-center justify-center rounded-sm border"
            >
              <Icon size={16} strokeWidth={1.75} />
            </span>
            <span>
              <span className="text-foreground block text-[14px] font-semibold">{label}</span>
              <span className="text-muted-foreground mt-1 block text-[13px] leading-relaxed">
                {description}
              </span>
            </span>
          </button>
        ))}
      </div>
    </>
  );
}

function SecretFields({
  vault,
  type,
  secret,
  onChangeType,
  onDirtyChange,
  onRequestClose,
}: {
  vault: Vault;
  type: SecretType;
  secret?: Secret | undefined;
  onChangeType?: (() => void) | undefined;
  /** Reports the form's dirty state upward, for the leave guards. */
  onDirtyChange: (dirty: boolean) => void;
  /** Cancel, but through the discard guard. */
  onRequestClose: () => void;
}) {
  const router = useRouter();
  const spec = secretTypeSpec(type);
  const create = useCreateSecret(vault.id);
  const update = useUpdateSecret(vault.id, secret?.id ?? "");
  const pending = create.isPending || update.isPending;
  const [formError, setFormError] = useState<string | null>(null);

  const {
    register,
    control,
    handleSubmit,
    setValue,
    formState: { errors, isDirty },
  } = useForm<FormValues>({
    defaultValues: {
      label: secret?.label ?? "",
      description: secret?.description ?? "",
      environmentTag: secret?.environmentTag ?? "other",
      tags: secret?.tags ?? [],
      expiresOn: toDateInput(secret?.expiresAt),
      fields: Object.fromEntries(spec.fields.map((f) => [f.name, secret?.fields?.[f.name] ?? ""])),
    },
  });

  const expiresOn = useWatch({ control, name: "expiresOn" });
  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);
  const { data: workspaceTags } = useWorkspaceTags();
  const tagSuggestions = (workspaceTags ?? []).map((t) => t.tag);

  const onSubmit = async (values: FormValues) => {
    setFormError(null);
    const expiresAt = values.expiresOn ? endOfLocalDay(values.expiresOn) : null;
    const expiryChanged = values.expiresOn !== toDateInput(secret?.expiresAt);
    const payload = {
      label: values.label.trim(),
      description: values.description.trim(),
      environmentTag: values.environmentTag,
      tags: values.tags,
      fields: values.fields,
      // Only send the expiry when it changed, so an unchanged past date on
      // an expired secret doesn't fail the "must be in the future" check.
      ...(expiryChanged ? { expiresAt } : {}),
    };
    try {
      if (secret) {
        const saved = await update.mutateAsync(payload);
        toast.success(
          "Secret saved",
          saved.currentVersionNumber > secret.currentVersionNumber
            ? `New values saved as version ${saved.currentVersionNumber}.`
            : undefined,
        );
        router.push(`/vaults/${vault.id}/secrets/${secret.id}`);
      } else {
        const created = await create.mutateAsync({ type, ...payload });
        toast.success("Secret stored", `${created.label} is encrypted in ${vault.name}.`);
        router.push(`/vaults/${vault.id}/secrets/${created.id}`);
      }
    } catch (err) {
      setFormError(getErrorMessage(err));
    }
  };

  return (
    <>
      <PageHeader
        title={secret ? `Edit ${secret.label}` : `New ${spec.label.toLowerCase()}`}
        description={spec.description}
        actions={
          onChangeType && (
            <button type="button" className={buttonStyles.ghost} onClick={onChangeType}>
              Change type
            </button>
          )
        }
      />
      <form onSubmit={handleSubmit(onSubmit)} noValidate className="mt-8 space-y-8">
        <fieldset className="border-border space-y-5 rounded-lg border p-5">
          <legend className="microcap px-1.5 text-[11px]">About</legend>
          <div>
            <label htmlFor="secret-label" className={labelStyles}>
              Label
            </label>
            <input
              id="secret-label"
              autoComplete="off"
              maxLength={SECRET_LABEL_MAX}
              disabled={pending}
              aria-invalid={errors.label ? true : undefined}
              {...register("label", {
                validate: (v) => v.trim() !== "" || "Label is required",
              })}
              className={`${fieldStyles} mt-2`}
              placeholder={spec.example}
            />
            {errors.label && (
              <p role="alert" className={fieldErrorStyles}>
                {errors.label.message}
              </p>
            )}
          </div>
          <div>
            <label htmlFor="secret-description" className={labelStyles}>
              Description <span className="tracking-normal normal-case">(optional)</span>
            </label>
            <textarea
              id="secret-description"
              rows={2}
              maxLength={SECRET_DESCRIPTION_MAX}
              disabled={pending}
              {...register("description")}
              className={`${fieldStyles} mt-2 resize-y`}
            />
          </div>
          <div className="grid gap-5 sm:grid-cols-[200px_minmax(0,1fr)]">
            <div>
              <label htmlFor="secret-env" className={labelStyles}>
                Environment
              </label>
              <select
                id="secret-env"
                disabled={pending}
                {...register("environmentTag")}
                className={`${fieldStyles} mt-2`}
              >
                {ENVIRONMENT_TAGS.map((e) => (
                  <option key={e.value} value={e.value}>
                    {e.label}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="secret-tags" className={labelStyles}>
                Tags
              </label>
              <div className="mt-2">
                <Controller
                  control={control}
                  name="tags"
                  render={({ field }) => (
                    <TagInput
                      id="secret-tags"
                      value={field.value}
                      onChange={field.onChange}
                      disabled={pending}
                      suggestions={tagSuggestions}
                    />
                  )}
                />
              </div>
            </div>
          </div>
          <div>
            <label htmlFor="secret-expiry" className={labelStyles}>
              Expires <span className="tracking-normal normal-case">(optional)</span>
            </label>
            <div className="mt-2 flex items-center gap-2">
              <input
                id="secret-expiry"
                type="date"
                min={todayDateInput()}
                disabled={pending}
                {...register("expiresOn", {
                  validate: (v) =>
                    !v ||
                    v === toDateInput(secret?.expiresAt) ||
                    v >= todayDateInput() ||
                    "Pick today or a later date",
                })}
                aria-invalid={errors.expiresOn ? true : undefined}
                className={`${fieldStyles} w-auto [color-scheme:dark]`}
              />
              {expiresOn && (
                <button
                  type="button"
                  className={buttonStyles.ghost}
                  onClick={() => setValue("expiresOn", "", { shouldDirty: true })}
                  disabled={pending}
                >
                  No expiry
                </button>
              )}
            </div>
            {errors.expiresOn ? (
              <p role="alert" className={fieldErrorStyles}>
                {errors.expiresOn.message}
              </p>
            ) : (
              <p className="text-faint mt-1.5 text-[12px]">
                At the end of that day it&apos;s marked expired. It stays readable.
              </p>
            )}
          </div>
        </fieldset>

        <fieldset className="border-border space-y-5 rounded-lg border p-5">
          <legend className="microcap px-1.5 text-[11px]">Values · encrypted</legend>
          {spec.fields.map((field) => (
            <ValueField
              key={field.name}
              field={field}
              disabled={pending}
              error={errors.fields?.[field.name]?.message}
              onGenerate={
                field.sensitive && !field.multiline
                  ? () =>
                      setValue(`fields.${field.name}`, generateSecretValue(), {
                        shouldDirty: true,
                        shouldValidate: true,
                      })
                  : undefined
              }
              registration={register(`fields.${field.name}`, {
                validate: (v) =>
                  !field.required || (v ?? "").trim() !== "" || `${field.label} is required`,
              })}
            />
          ))}
          <p className="text-faint text-[12.5px]">
            Values are encrypted with AES-256-GCM before they&apos;re stored and only decrypted when
            someone reveals them.
          </p>
        </fieldset>

        {formError && (
          <p role="alert" className="text-error font-mono text-[12.5px] tabular-nums">
            {formError}
          </p>
        )}
        <div className="flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.outline}
            disabled={pending}
            onClick={onRequestClose}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary} disabled={pending}>
            {pending ? "Saving…" : secret ? "Save changes" : "Store secret"}
          </button>
        </div>
      </form>
    </>
  );
}

function ValueField({
  field,
  disabled,
  error,
  onGenerate,
  registration,
}: {
  field: SecretFieldSpec;
  disabled: boolean;
  error: string | undefined;
  /** Sensitive single-line fields can be filled by the generator. */
  onGenerate?: (() => void) | undefined;
  registration: ReturnType<ReturnType<typeof useForm<FormValues>>["register"]>;
}) {
  const [shown, setShown] = useState(false);
  const id = `field-${field.name}`;
  const common = {
    id,
    disabled,
    autoComplete: "off",
    spellCheck: false,
    placeholder: field.placeholder,
    "aria-invalid": error ? true : undefined,
    ...registration,
  } as const;

  return (
    <div>
      <label htmlFor={id} className={labelStyles}>
        {field.label}
        {!field.required && <span className="tracking-normal normal-case"> (optional)</span>}
      </label>
      {field.multiline ? (
        <textarea
          {...common}
          rows={field.name === "content" || field.name === "privateKey" ? 8 : 3}
          className={`${fieldStyles} mt-2 resize-y`}
        />
      ) : (
        <div className="relative mt-2">
          <input
            {...common}
            type={field.sensitive && !shown ? "password" : "text"}
            className={`${fieldStyles} ${field.sensitive ? (onGenerate ? "pr-22" : "pr-12") : ""}`}
          />
          {onGenerate && (
            <button
              type="button"
              onClick={() => {
                onGenerate();
                setShown(true); // a generated value is worth seeing once
              }}
              disabled={disabled}
              aria-label={`Generate ${field.label.toLowerCase()}`}
              className="text-faint hover:text-foreground absolute top-1/2 right-10 flex size-9 -translate-y-1/2 items-center justify-center transition-colors"
            >
              <WandSparkles size={15} strokeWidth={1.75} />
            </button>
          )}
          {field.sensitive && (
            <button
              type="button"
              onClick={() => setShown(!shown)}
              aria-label={shown ? `Hide ${field.label}` : `Show ${field.label}`}
              className="text-faint hover:text-foreground absolute top-1/2 right-1 flex size-9 -translate-y-1/2 items-center justify-center transition-colors"
            >
              {shown ? (
                <EyeOff size={15} strokeWidth={1.75} />
              ) : (
                <Eye size={15} strokeWidth={1.75} />
              )}
            </button>
          )}
        </div>
      )}
      {error && (
        <p role="alert" className={fieldErrorStyles}>
          {error}
        </p>
      )}
    </div>
  );
}
