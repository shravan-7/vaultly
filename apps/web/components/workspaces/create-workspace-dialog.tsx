"use client";

import { useForm, useWatch } from "react-hook-form";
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
import { useCreateWorkspace } from "@/lib/workspace/hooks";
import { slugify } from "@/lib/workspace/slug";
import { WORKSPACE_NAME_MAX } from "@/types";

const schema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Name is required")
    .max(WORKSPACE_NAME_MAX, `Name must be at most ${WORKSPACE_NAME_MAX} characters`),
});

type FormValues = z.infer<typeof schema>;

/**
 * CreateWorkspaceDialog - name a new workspace
 *
 * The address (slug) is derived from the name and previewed live; the server
 * owns the final value and suffixes it if that address is taken. The new
 * workspace becomes the current one.
 */
export function CreateWorkspaceDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const create = useCreateWorkspace();
  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors },
  } = useForm<FormValues>({ resolver: zodResolver(schema), defaultValues: { name: "" } });

  const name = useWatch({ control, name: "name" });

  const close = (next: boolean) => {
    if (create.isPending) return;
    if (!next) {
      reset();
      create.reset();
    }
    onOpenChange(next);
  };

  const onSubmit = async ({ name }: FormValues) => {
    try {
      const ws = await create.mutateAsync({ name });
      toast.success("Workspace created", `${ws.name} is now your current workspace.`);
      close(false);
    } catch (err) {
      setError("name", {
        message:
          getErrorCode(err) === "conflict"
            ? "You already have a workspace with this name."
            : getErrorMessage(err),
      });
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={close}
      title="New workspace"
      description="A workspace holds its own vaults and secrets, separate from your others."
    >
      <form onSubmit={handleSubmit(onSubmit)} noValidate>
        <label htmlFor="workspace-name" className={labelStyles}>
          Name
        </label>
        <input
          id="workspace-name"
          autoComplete="off"
          autoFocus
          maxLength={WORKSPACE_NAME_MAX}
          placeholder="Acme Corp"
          aria-invalid={errors.name ? true : undefined}
          aria-describedby={errors.name ? "workspace-name-error" : "workspace-slug"}
          disabled={create.isPending}
          {...register("name")}
          className={`${fieldStyles} mt-2`}
        />
        {errors.name ? (
          <p id="workspace-name-error" role="alert" className={fieldErrorStyles}>
            {errors.name.message}
          </p>
        ) : (
          <p
            id="workspace-slug"
            className="text-muted-foreground mt-2 font-mono text-sm tabular-nums"
          >
            address · <span className="text-muted-foreground">{slugify(name || "")}</span>
          </p>
        )}

        <div className="mt-7 flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => close(false)}
            disabled={create.isPending}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary} disabled={create.isPending}>
            {create.isPending ? "Creating…" : "Create workspace"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
