"use client";

import { useEffect } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "@/lib/zod";
import {
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { useCreateVault, useUpdateVault } from "@/lib/vaults/hooks";
import { VAULT_DESCRIPTION_MAX, VAULT_NAME_MAX, type Vault } from "@/types";

const schema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Name is required")
    .max(VAULT_NAME_MAX, `Name must be at most ${VAULT_NAME_MAX} characters`),
  description: z
    .string()
    .trim()
    .max(VAULT_DESCRIPTION_MAX, `Description must be at most ${VAULT_DESCRIPTION_MAX} characters`),
});

type FormValues = z.infer<typeof schema>;

const DEFAULTS: FormValues = { name: "", description: "" };

/**
 * VaultFormDialog - create a vault, or edit one when `vault` is given
 *
 * Its name, and an optional description.
 */
export function VaultFormDialog({
  open,
  onOpenChange,
  vault,
  onCreated,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  vault?: Vault;
  onCreated?: (vault: Vault) => void;
}) {
  const create = useCreateVault();
  const update = useUpdateVault();
  const pending = create.isPending || update.isPending;
  const editing = !!vault;

  const {
    register,
    handleSubmit,
    reset,
    setError,
    formState: { errors, isDirty },
  } = useForm<FormValues>({ resolver: zodResolver(schema), defaultValues: DEFAULTS });

  // Load the vault's values each time the dialog opens.
  useEffect(() => {
    if (open) {
      reset(vault ? { name: vault.name, description: vault.description } : DEFAULTS);
    }
  }, [open, vault, reset]);

  const close = (next: boolean) => {
    if (pending) return;
    onOpenChange(next);
  };

  const onSubmit = async (values: FormValues) => {
    try {
      if (vault) {
        await update.mutateAsync({ id: vault.id, patch: values });
        toast.success("Vault updated");
      } else {
        const created = await create.mutateAsync(values);
        toast.success("Vault created", `${created.name} is ready for secrets.`);
        onCreated?.(created);
      }
      onOpenChange(false);
    } catch (err) {
      setError("name", {
        message:
          getErrorCode(err) === "conflict"
            ? "This workspace already has a vault with this name."
            : getErrorMessage(err),
      });
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={close}
      title={editing ? "Edit vault" : "New vault"}
      description={
        editing ? undefined : "Group related secrets — by environment, team, or service."
      }
    >
      <form onSubmit={handleSubmit(onSubmit)} noValidate className="space-y-5">
        <div>
          <label htmlFor="vault-name" className={labelStyles}>
            Name
          </label>
          <input
            id="vault-name"
            autoComplete="off"
            autoFocus
            maxLength={VAULT_NAME_MAX}
            placeholder="Production"
            aria-invalid={errors.name ? true : undefined}
            aria-describedby={errors.name ? "vault-name-error" : undefined}
            disabled={pending}
            {...register("name")}
            className={`${fieldStyles} mt-2`}
          />
          {errors.name && (
            <p id="vault-name-error" role="alert" className={fieldErrorStyles}>
              {errors.name.message}
            </p>
          )}
        </div>

        <div>
          <label htmlFor="vault-description" className={labelStyles}>
            Description <span className="tracking-normal normal-case">(optional)</span>
          </label>
          <textarea
            id="vault-description"
            rows={3}
            maxLength={VAULT_DESCRIPTION_MAX}
            placeholder="Production credentials for the payments stack"
            aria-invalid={errors.description ? true : undefined}
            disabled={pending}
            {...register("description")}
            className={`${fieldStyles} mt-2 resize-y`}
          />
          {errors.description && (
            <p role="alert" className={fieldErrorStyles}>
              {errors.description.message}
            </p>
          )}
        </div>

        <div className="flex justify-end gap-3 pt-2">
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => close(false)}
            disabled={pending}
          >
            Cancel
          </button>
          <button
            type="submit"
            className={buttonStyles.primary}
            disabled={pending || (editing && !isDirty)}
          >
            {pending ? "Saving…" : editing ? "Save changes" : "Create vault"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
