import { useEffect, useState } from "react";
import { useRouter } from "@/lib/navigation";
import {
  Controller,
  useFieldArray,
  useForm,
  useWatch,
  type Control,
  type UseFormRegisterReturn,
} from "react-hook-form";
import { Eye, EyeOff, Plus, WandSparkles, X } from "lucide-react";
import {
  ConfirmDialog,
  PageHeader,
  buttonStyles,
  fieldErrorStyles,
  codeFieldStyles,
  fieldStyles,
  labelStyles,
  toast,
  legendStyles,
} from "@/components/app";
import { generateSecretValue } from "@/lib/secrets/generate";
import { VaultSelect } from "@/components/vaults/vault-select";
import { useDocumentTitle } from "@/hooks/use-document-title";
import { getErrorMessage } from "@/lib/api-errors";
import { useIdle } from "@/hooks/use-idle";
import { useLeaveGuard } from "@/hooks/use-leave-guard";
import { endOfLocalDay, toDateInput, todayDateInput } from "@/lib/format";
import { useCreateSecret, useUpdateSecret, useWorkspaceTags } from "@/lib/secrets/hooks";
import { parseOneTimeKey } from "@/lib/secrets/one-time";
import { SECRET_TYPES, secretTypeSpec, type SecretFieldSpec } from "@/lib/secrets/types";
import {
  CUSTOM_FIELD_NAME_MAX,
  ENVIRONMENT_TAGS,
  SECRET_DESCRIPTION_MAX,
  SECRET_LABEL_MAX,
  SECRET_MAX_CUSTOM_FIELDS,
  type CustomField,
  type EnvironmentTag,
  type Secret,
  type SecretType,
  type Vault,
} from "@/types";
import { GeneratorPanel } from "./generator-panel";
import { TagInput } from "./tag-input";

/** Shown values are covered after this long without a key or a click. */
export const COVER_AFTER_MS = 60_000;

interface FormValues {
  vaultId: string;
  label: string;
  description: string;
  environmentTag: EnvironmentTag;
  tags: string[];
  /** yyyy-mm-dd, or "" for no expiry. */
  expiresOn: string;
  /** Days, as the select has them, or "" for no reminder. */
  rotateEvery: string;
  fields: Record<string, string>;
  customFields: CustomField[];
}

const ROTATE_DAYS = [30, 60, 90, 180, 365];

/** The usual ones, and the secret's own when it was set to another. */
const rotateChoices = (own: number | null | undefined) =>
  own && !ROTATE_DAYS.includes(own) ? [...ROTATE_DAYS, own].sort((a, b) => a - b) : ROTATE_DAYS;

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
  /** Absent for a new secret whose vault is chosen in the form. */
  vault?: Vault;
  /** The secret to edit, revealed (fields present). Absent = create. */
  secret?: Secret;
}) {
  const router = useRouter();
  useDocumentTitle(secret && `Edit ${secret.label}`);
  const [type, setType] = useState<SecretType | null>(secret?.type ?? null);
  const [dirty, setDirty] = useState(false);
  const backHref = !vault
    ? "/secrets"
    : secret
      ? `/vaults/${vault.id}/secrets/${secret.id}`
      : `/vaults/${vault.id}`;

  // Leaving with unsaved values loses them, whichever way out is taken.
  const guard = useLeaveGuard(dirty);

  return (
    <div className="max-w-3xl">
      {type ? (
        <SecretFields
          vault={vault}
          type={type}
          secret={secret}
          onChangeType={
            secret
              ? undefined
              : () =>
                  guard.ask(() => {
                    setDirty(false);
                    setType(null);
                  })
          }
          onDirtyChange={setDirty}
          onRequestClose={() => guard.ask(() => router.replace(backHref))}
        />
      ) : (
        <TypePicker onPick={setType} vaultName={vault?.name} />
      )}
      <ConfirmDialog
        open={guard.asking}
        onOpenChange={(open) => !open && guard.stay()}
        title="Discard your changes?"
        description="What you typed here isn't saved, and will be lost."
        confirmLabel="Discard changes"
        onConfirm={async () => guard.leave()}
      />
    </div>
  );
}

function TypePicker({
  onPick,
  vaultName,
}: {
  onPick: (type: SecretType) => void;
  vaultName: string | undefined;
}) {
  return (
    <>
      <PageHeader
        title="New secret"
        description={`What are you storing${vaultName ? ` in ${vaultName}` : ""}? Each type has its own fields.`}
      />
      <ul className="mt-8 grid gap-3 sm:grid-cols-2">
        {SECRET_TYPES.map(({ type, label, description, icon: Icon }) => (
          <li key={type} className="flex">
            <button
              type="button"
              onClick={() => onPick(type)}
              className="border-border bg-card hover:border-field hover:bg-muted flex w-full items-start gap-4 rounded-xl border p-4 text-left transition-colors"
            >
              <span
                aria-hidden="true"
                className="bg-muted text-muted-foreground flex size-10 shrink-0 items-center justify-center rounded-lg"
              >
                <Icon size={18} strokeWidth={1.75} />
              </span>
              <span>
                <span className="text-foreground block text-base font-semibold">{label}</span>
                <span className="text-muted-foreground mt-1 block text-sm leading-relaxed">
                  {description}
                </span>
              </span>
            </button>
          </li>
        ))}
      </ul>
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
  vault: Vault | undefined;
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
  const create = useCreateSecret();
  const update = useUpdateSecret(vault?.id ?? "", secret?.id ?? "");
  const pending = create.isPending || update.isPending;
  const [formError, setFormError] = useState<string | null>(null);
  // Values left on screen are covered again when nobody is using the form.
  const idle = useIdle(COVER_AFTER_MS);

  const {
    register,
    control,
    handleSubmit,
    setValue,
    formState: { errors, isDirty },
  } = useForm<FormValues>({
    defaultValues: {
      vaultId: vault?.id ?? "",
      label: secret?.label ?? "",
      description: secret?.description ?? "",
      environmentTag: secret?.environmentTag ?? "other",
      tags: secret?.tags ?? [],
      expiresOn: toDateInput(secret?.expiresAt),
      rotateEvery: secret?.rotateEveryDays?.toString() ?? "",
      fields: Object.fromEntries(spec.fields.map((f) => [f.name, secret?.fields?.[f.name] ?? ""])),
      customFields: secret?.customFields ?? [],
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
      customFields: values.customFields.map((c) => ({ ...c, name: c.name.trim() })),
      // Only send the expiry when it changed, so an unchanged past date on
      // an expired secret doesn't fail the "must be in the future" check.
      ...(expiryChanged ? { expiresAt } : {}),
      rotateEveryDays: values.rotateEvery ? Number(values.rotateEvery) : null,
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
        router.replace(`/vaults/${secret.vaultId}/secrets/${secret.id}`);
      } else {
        const created = await create.mutateAsync({
          vaultId: values.vaultId,
          input: { type, ...payload },
        });
        toast.success("Secret stored", `${created.label} is encrypted.`);
        router.replace(`/vaults/${created.vaultId}/secrets/${created.id}`);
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
            <button type="button" className={buttonStyles.outline} onClick={onChangeType}>
              Change type
            </button>
          )
        }
      />
      <form onSubmit={handleSubmit(onSubmit)} noValidate className="mt-8 space-y-8">
        <div className="space-y-5">
          {!vault && (
            <VaultSelect
              id="secret-vault"
              autoFocus
              disabled={pending}
              error={errors.vaultId?.message}
              registration={register("vaultId", { required: "Choose a vault" })}
              choose={(id) => setValue("vaultId", id)}
            />
          )}
          <div>
            <label htmlFor="secret-label" className={labelStyles}>
              Label
            </label>
            <input
              id="secret-label"
              // A new secret starts with its name; an edit is for any of the fields.
              autoFocus={!!vault && !secret}
              autoComplete="off"
              maxLength={SECRET_LABEL_MAX}
              disabled={pending}
              aria-invalid={errors.label ? true : undefined}
              aria-describedby={errors.label ? "secret-label-error" : undefined}
              {...register("label", {
                validate: (v) => v.trim() !== "" || "Label is required",
              })}
              className={`${fieldStyles} mt-2`}
              placeholder={spec.example}
            />
            {errors.label && (
              <p id="secret-label-error" role="alert" className={fieldErrorStyles}>
                {errors.label.message}
              </p>
            )}
          </div>
        </div>

        <fieldset className="border-border space-y-5 border-t pt-8">
          <legend className={legendStyles}>Values, encrypted</legend>
          {spec.fields.map((field) => (
            <ValueField
              key={field.name}
              idle={idle}
              filled={Boolean(secret?.fields?.[field.name])}
              field={field}
              disabled={pending}
              error={errors.fields?.[field.name]?.message}
              onGenerated={
                field.sensitive && !field.multiline && !field.oneTime
                  ? (value) =>
                      setValue(`fields.${field.name}`, value, {
                        shouldDirty: true,
                        shouldValidate: true,
                      })
                  : undefined
              }
              registration={register(`fields.${field.name}`, {
                validate: (v) => valueProblem(field, v) ?? true,
              })}
            />
          ))}
          <p className="text-muted-foreground text-sm">
            Values are encrypted with AES-256-GCM before they&apos;re stored and only decrypted when
            someone reveals them.
          </p>
        </fieldset>

        <CustomFieldsEditor
          control={control}
          register={register}
          errors={errors}
          disabled={pending}
          idle={idle}
          reserved={spec.fields.flatMap((f) => [f.name, f.label])}
        />

        <fieldset className="border-border space-y-5 border-t pt-8">
          <legend className={legendStyles}>Details</legend>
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
                aria-describedby={errors.expiresOn ? "secret-expiry-error" : "secret-expiry-hint"}
                className={`${fieldStyles} w-auto!`}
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
              <p id="secret-expiry-error" role="alert" className={fieldErrorStyles}>
                {errors.expiresOn.message}
              </p>
            ) : (
              <p id="secret-expiry-hint" className="text-muted-foreground mt-1.5 text-sm">
                At the end of that day it&apos;s marked expired. It stays readable.
              </p>
            )}
          </div>
          <div>
            <label htmlFor="secret-rotate" className={labelStyles}>
              Change every <span className="tracking-normal normal-case">(optional)</span>
            </label>
            <select
              id="secret-rotate"
              disabled={pending}
              {...register("rotateEvery")}
              aria-describedby="secret-rotate-hint"
              className={`${fieldStyles} mt-2 w-auto!`}
            >
              <option value="">No reminder</option>
              {rotateChoices(secret?.rotateEveryDays).map((days) => (
                <option key={days} value={days}>
                  {days === 365 ? "1 year" : `${days} days`}
                </option>
              ))}
            </select>
            <p id="secret-rotate-hint" className="text-muted-foreground mt-1.5 text-sm">
              Counted from its last new value. When it&apos;s due, whoever looks after it is
              reminded. It keeps working.
            </p>
          </div>
        </fieldset>

        <div className="save-bar bg-background border-border sticky bottom-0 z-20 -mx-1 flex flex-wrap items-center justify-end gap-3 border-t px-1 py-4">
          {formError && (
            <p role="alert" className="text-error min-w-0 flex-1 basis-60 text-sm">
              {formError}
            </p>
          )}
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

/**
 * A long value, covered. Not an input: a password input drops newlines, and
 * the form would save the flattened value. The value stays in the form's
 * state while its textarea is unmounted.
 */
function CoveredValue({ label, errorId }: { label: string; errorId?: string | undefined }) {
  return (
    <div
      role="textbox"
      aria-label={`${label} (hidden)`}
      aria-readonly="true"
      aria-invalid={errorId ? true : undefined}
      aria-describedby={errorId}
      className={`${codeFieldStyles} text-faint pr-12 tracking-[0.2em]`}
    >
      ••••••••
    </div>
  );
}

/** What's wrong with a value, or null. */
export function valueProblem(field: SecretFieldSpec, value: string | undefined): string | null {
  const text = (value ?? "").trim();
  if (!text) return field.required ? `${field.label} is required` : null;
  if (field.oneTime && !parseOneTimeKey(text)) return "This isn't a one-time code key";
  return null;
}

export function ValueField({
  field,
  disabled,
  idle,
  filled,
  error,
  onGenerated,
  registration,
}: {
  field: SecretFieldSpec;
  disabled: boolean;
  /** Nobody is using the form: cover what's shown. */
  idle: boolean;
  /** It opened with a value, which starts covered. */
  filled: boolean;
  error: string | undefined;
  /** Sensitive single-line fields can be filled by the generator. */
  onGenerated?: ((value: string) => void) | undefined;
  registration: UseFormRegisterReturn;
}) {
  // A new long value is typed in the open; one that's already there isn't shown unasked.
  const startShown = !!field.multiline && !filled;
  const [shown, setShown] = useState(startShown);
  if (idle && shown && !(field.multiline && !field.sensitive)) setShown(false);
  const [generating, setGenerating] = useState(false);
  const id = `field-${field.name}`;
  const common = {
    id,
    disabled,
    // The value belongs to someone else's system: browsers and password
    // managers shouldn't offer to fill it or keep it.
    autoComplete: field.sensitive ? "new-password" : "off",
    "data-1p-ignore": true,
    "data-lpignore": "true",
    "data-bwignore": true,
    spellCheck: false,
    placeholder: field.placeholder,
    "aria-invalid": error ? true : undefined,
    "aria-describedby": error ? `${id}-error` : field.hint ? `${id}-hint` : undefined,
    ...registration,
  } as const;

  return (
    <div>
      <label htmlFor={id} className={labelStyles}>
        {field.label}
        {!field.required && <span className="tracking-normal normal-case"> (optional)</span>}
      </label>
      {field.multiline && field.sensitive ? (
        <div className="relative mt-2">
          {shown ? (
            <textarea {...common} rows={8} className={`${codeFieldStyles} resize-y pr-12`} />
          ) : (
            <CoveredValue label={field.label} errorId={error ? `${id}-error` : undefined} />
          )}
          <button
            type="button"
            onClick={() => setShown(!shown)}
            aria-label={shown ? `Hide ${field.label}` : `Show ${field.label}`}
            className="text-faint hover:text-foreground absolute top-0.5 right-0 flex size-11 items-center justify-center transition-colors lg:top-1 lg:right-1 lg:size-9"
          >
            {shown ? <EyeOff size={17} strokeWidth={1.75} /> : <Eye size={17} strokeWidth={1.75} />}
          </button>
        </div>
      ) : field.multiline ? (
        <textarea {...common} rows={3} className={`${codeFieldStyles} mt-2 resize-y`} />
      ) : (
        <div className="relative mt-2">
          <input
            {...common}
            type={field.sensitive && !shown ? "password" : "text"}
            className={`${codeFieldStyles} ${field.sensitive ? (onGenerated ? "pr-22" : "pr-12") : ""}`}
          />
          {onGenerated && (
            <button
              type="button"
              onClick={() => {
                // The quick reflex: a strong value at once; the panel
                // under the field changes how it's made.
                onGenerated(generateSecretValue());
                setShown(true); // a generated value is worth seeing once
                setGenerating(true);
              }}
              disabled={disabled}
              aria-label={`Generate ${field.label.toLowerCase()}`}
              aria-expanded={generating}
              aria-controls={generating ? `${id}-generator` : undefined}
              className="text-faint hover:text-foreground absolute top-1/2 right-11 flex size-11 -translate-y-1/2 items-center justify-center transition-colors lg:right-10 lg:size-9"
            >
              <WandSparkles size={17} strokeWidth={1.75} />
            </button>
          )}
          {field.sensitive && (
            <button
              type="button"
              onClick={() => setShown(!shown)}
              aria-label={shown ? `Hide ${field.label}` : `Show ${field.label}`}
              className="text-faint hover:text-foreground absolute top-1/2 right-0 flex size-11 -translate-y-1/2 items-center justify-center transition-colors lg:right-1 lg:size-9"
            >
              {shown ? (
                <EyeOff size={17} strokeWidth={1.75} />
              ) : (
                <Eye size={17} strokeWidth={1.75} />
              )}
            </button>
          )}
        </div>
      )}
      {onGenerated && generating && !disabled && (
        <GeneratorPanel
          id={`${id}-generator`}
          fieldLabel={field.label}
          onValue={onGenerated}
          onClose={() => setGenerating(false)}
        />
      )}
      {error ? (
        <p id={`${id}-error`} role="alert" className={fieldErrorStyles}>
          {error}
        </p>
      ) : (
        field.hint && (
          <p id={`${id}-hint`} className="text-muted-foreground mt-1.5 text-sm">
            {field.hint}
          </p>
        )
      )}
    </div>
  );
}

/**
 * CustomFieldsEditor - fields the user names, on any type (Slice 9.2)
 *
 * Kept in the same encrypted blob as the type's own values. A hidden one is
 * masked wherever it's shown until someone asks to see it. Names follow the
 * API's rules: one line, at most 64 characters, unique ignoring case, and
 * not one of the type's own fields.
 */
function CustomFieldsEditor({
  control,
  register,
  errors,
  disabled,
  idle,
  reserved,
}: {
  control: Control<FormValues>;
  register: ReturnType<typeof useForm<FormValues>>["register"];
  errors: ReturnType<typeof useForm<FormValues>>["formState"]["errors"];
  disabled: boolean;
  idle: boolean;
  /** The type's own field names and labels, which a custom field can't take. */
  reserved: string[];
}) {
  const { fields, append, remove } = useFieldArray({ control, name: "customFields" });
  const current = useWatch({ control, name: "customFields" });
  const taken = new Set(reserved.map((r) => r.toLowerCase()));
  const full = fields.length >= SECRET_MAX_CUSTOM_FIELDS;

  return (
    <fieldset className="border-border space-y-4 border-t pt-8">
      <legend className={legendStyles}>Custom fields, encrypted</legend>
      {fields.length === 0 && (
        <p className="text-muted-foreground text-sm">
          Anything this type doesn&apos;t have a place for: a PIN, a recovery code, an account
          number.
        </p>
      )}
      {fields.map((row, index) => (
        <CustomFieldRow
          key={row.id}
          index={index}
          hidden={current?.[index]?.hidden ?? row.hidden}
          disabled={disabled}
          idle={idle}
          nameError={errors.customFields?.[index]?.name?.message}
          onRemove={() => remove(index)}
          nameRegistration={register(`customFields.${index}.name`, {
            validate: (raw) => {
              const name = raw.trim();
              if (name === "") return "Name the field";
              if ([...name].length > CUSTOM_FIELD_NAME_MAX)
                return `At most ${CUSTOM_FIELD_NAME_MAX} characters`;
              if (taken.has(name.toLowerCase()))
                return "This type already has a field by that name";
              const twice = (current ?? []).some(
                (other, i) => i < index && other.name.trim().toLowerCase() === name.toLowerCase(),
              );
              return !twice || "Another custom field has this name";
            },
          })}
          valueRegistration={register(`customFields.${index}.value`)}
          hiddenRegistration={register(`customFields.${index}.hidden`)}
        />
      ))}
      <button
        type="button"
        className={buttonStyles.ghost}
        disabled={disabled || full}
        onClick={() => append({ name: "", value: "", hidden: false })}
      >
        <Plus size={17} strokeWidth={1.75} aria-hidden="true" />
        {full ? `At most ${SECRET_MAX_CUSTOM_FIELDS} custom fields` : "Add custom field"}
      </button>
    </fieldset>
  );
}

function CustomFieldRow({
  index,
  hidden,
  disabled,
  idle,
  nameError,
  onRemove,
  nameRegistration,
  valueRegistration,
  hiddenRegistration,
}: {
  index: number;
  hidden: boolean;
  disabled: boolean;
  idle: boolean;
  nameError: string | undefined;
  onRemove: () => void;
  nameRegistration: ReturnType<ReturnType<typeof useForm<FormValues>>["register"]>;
  valueRegistration: ReturnType<ReturnType<typeof useForm<FormValues>>["register"]>;
  hiddenRegistration: ReturnType<ReturnType<typeof useForm<FormValues>>["register"]>;
}) {
  const [shown, setShown] = useState(false);
  if (idle && shown) setShown(false);
  const n = index + 1;
  const masked = hidden && !shown;
  const valueProps = {
    "aria-label": `Custom field ${n} value`,
    autoComplete: "off",
    spellCheck: false,
    disabled,
    placeholder: "Value",
    ...valueRegistration,
  } as const;

  return (
    <div className="grid gap-2 sm:grid-cols-[minmax(0,180px)_minmax(0,1fr)_auto] sm:items-start">
      <div>
        <input
          aria-label={`Custom field ${n} name`}
          autoComplete="off"
          maxLength={CUSTOM_FIELD_NAME_MAX}
          placeholder="Name"
          disabled={disabled}
          aria-invalid={nameError ? true : undefined}
          aria-describedby={nameError ? `custom-${n}-error` : undefined}
          {...nameRegistration}
          className={fieldStyles}
        />
        {nameError && (
          <p id={`custom-${n}-error`} role="alert" className={fieldErrorStyles}>
            {nameError}
          </p>
        )}
      </div>
      <div className="relative">
        {masked ? (
          <CoveredValue label={`Custom field ${n} value`} />
        ) : (
          <textarea {...valueProps} rows={1} className={`${codeFieldStyles} resize-y pr-12`} />
        )}
        {hidden && (
          <button
            type="button"
            onClick={() => setShown(!shown)}
            aria-label={shown ? `Hide custom field ${n}` : `Show custom field ${n}`}
            className="text-faint hover:text-foreground absolute top-0.5 right-0 flex size-11 items-center justify-center transition-colors lg:top-1 lg:right-1 lg:size-9"
          >
            {shown ? <EyeOff size={17} strokeWidth={1.75} /> : <Eye size={17} strokeWidth={1.75} />}
          </button>
        )}
      </div>
      <div className="flex items-center gap-1 sm:pt-1.5">
        <label className="text-muted-foreground flex items-center gap-2 px-2 text-sm">
          <input
            type="checkbox"
            disabled={disabled}
            {...hiddenRegistration}
            className="accent-brand size-4"
          />
          Hidden
        </label>
        <button
          type="button"
          onClick={onRemove}
          disabled={disabled}
          aria-label={`Remove custom field ${n}`}
          className="text-faint hover:text-foreground hover:bg-muted flex size-11 items-center justify-center rounded-lg transition-colors lg:size-9"
        >
          <X size={17} strokeWidth={1.75} />
        </button>
      </div>
    </div>
  );
}
