"use client";

import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "@/lib/zod";
import { useQueryClient } from "@tanstack/react-query";
import { buttonStyles, fieldErrorStyles, fieldStyles, labelStyles, toast } from "@/components/app";
import { ME_QUERY_KEY, useMe } from "@/lib/account/hooks";
import { getErrorMessage } from "@/lib/api-errors";
import { MAX_PASSWORD_LENGTH, newPasswordSchema } from "@/lib/auth/password-policy";
import { accountService } from "@/services/account";

const schema = z
  .object({
    password: newPasswordSchema,
    confirmPassword: z.string().min(1, "Confirm the new password"),
  })
  .refine((v) => v.password === v.confirmPassword, {
    message: "The passwords don't match",
    path: ["confirmPassword"],
  });

type Values = z.infer<typeof schema>;

/**
 * ChangePassword - a new password for the signed-in account (Slice 7.2)
 *
 * The API asks this session to confirm it's you first (the shared
 * re-verification dialog), signs every other device out, and emails the
 * account. An account made with Google or GitHub sets its first password
 * here.
 */
export function ChangePassword() {
  const { data: me } = useMe();
  const queryClient = useQueryClient();
  const hasPassword = me?.hasPassword ?? true;

  const {
    register,
    handleSubmit,
    reset,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { password: "", confirmPassword: "" },
  });

  const onSubmit = async ({ password }: Values) => {
    try {
      await accountService.changePassword(password);
      reset();
      void queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
      toast.success(
        hasPassword ? "Password changed" : "Password set",
        "Every other device was signed out.",
      );
    } catch (err) {
      setError("password", { message: getErrorMessage(err) });
    }
  };

  return (
    <section aria-labelledby="password-heading" className="border-border bg-card rounded-xl border">
      <header className="border-border border-b px-5 py-4">
        <h2 id="password-heading" className="text-foreground text-[15px] font-semibold">
          {hasPassword ? "Change password" : "Set a password"}
        </h2>
        <p className="text-muted-foreground mt-1 text-[13px]">
          {hasPassword
            ? "Other devices are signed out, and we email you that it changed."
            : "You sign in with a provider today. A password lets you sign in without it."}
        </p>
      </header>
      <form onSubmit={handleSubmit(onSubmit)} noValidate className="grid gap-5 p-5 sm:grid-cols-2">
        <div>
          <label htmlFor="new-password" className={labelStyles}>
            New password
          </label>
          <input
            id="new-password"
            type="password"
            autoComplete="new-password"
            maxLength={MAX_PASSWORD_LENGTH}
            aria-invalid={errors.password ? true : undefined}
            aria-describedby={errors.password ? "new-password-error" : undefined}
            disabled={isSubmitting}
            {...register("password")}
            className={`${fieldStyles} mt-2`}
          />
          {errors.password && (
            <p id="new-password-error" role="alert" className={fieldErrorStyles}>
              {errors.password.message}
            </p>
          )}
        </div>
        <div>
          <label htmlFor="confirm-new-password" className={labelStyles}>
            Confirm new password
          </label>
          <input
            id="confirm-new-password"
            type="password"
            autoComplete="new-password"
            maxLength={MAX_PASSWORD_LENGTH}
            aria-invalid={errors.confirmPassword ? true : undefined}
            aria-describedby={errors.confirmPassword ? "confirm-new-password-error" : undefined}
            disabled={isSubmitting}
            {...register("confirmPassword")}
            className={`${fieldStyles} mt-2`}
          />
          {errors.confirmPassword && (
            <p id="confirm-new-password-error" role="alert" className={fieldErrorStyles}>
              {errors.confirmPassword.message}
            </p>
          )}
        </div>
        <div className="sm:col-span-2">
          <button type="submit" className={buttonStyles.primary} disabled={isSubmitting}>
            {isSubmitting ? "Saving…" : hasPassword ? "Change password" : "Set password"}
          </button>
        </div>
      </form>
    </section>
  );
}
