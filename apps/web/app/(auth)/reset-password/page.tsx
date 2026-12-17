"use client";

import { useState } from "react";
import Link from "next/link";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import {
  AuthField,
  AuthSheet,
  PasswordInput,
  StrengthMeter,
  authLinkClass,
  authPrimaryClass,
} from "@/components/auth/auth-sheet";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { forgetLocalSession } from "@/lib/auth";
import {
  getPasswordStrength,
  MIN_PASSWORD_LENGTH,
  newPasswordSchema,
} from "@/lib/auth/password-policy";
import { fragmentParam, useLocationValue } from "@/lib/use-location";
import { authService } from "@/services/auth";

const schema = z
  .object({
    password: newPasswordSchema,
    confirmPassword: z.string().min(1, "Please confirm your password"),
  })
  .refine((data) => data.password === data.confirmPassword, {
    message: "Passwords do not match",
    path: ["confirmPassword"],
  });

type ResetForm = z.infer<typeof schema>;

/**
 * Reset Password - where the emailed link lands (Slice 2.2)
 *
 * The single-use token rides in the URL fragment, which never reaches a
 * server. On success every session has been signed out by the API, this
 * one included, so the tab forgets its session and goes to sign-in,
 * replacing this history entry so the token doesn't linger in Back.
 */
export default function ResetPasswordPage() {
  const token = useLocationValue((location) => fragmentParam(location, "token"));
  const [linkDead, setLinkDead] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const {
    register,
    handleSubmit,
    control,
    formState: { errors, isSubmitting },
  } = useForm<ResetForm>({
    resolver: zodResolver(schema),
    defaultValues: { password: "", confirmPassword: "" },
  });
  const password = useWatch({ control, name: "password" });
  const strength = getPasswordStrength(password);

  const onSubmit = async ({ password: newPassword }: ResetForm) => {
    if (!token) return;
    setError(null);
    try {
      await authService.resetPassword(token, newPassword);
      forgetLocalSession();
      window.location.replace("/signin?reset=1");
    } catch (err) {
      if (getErrorCode(err) === "invalid_auth") setLinkDead(true);
      else setError(getErrorMessage(err));
    }
  };

  // Still reading the URL (server render and hydration).
  if (token === null)
    return (
      <AuthSheet eyebrow="Reset password" title="Choose a new password">
        {null}
      </AuthSheet>
    );

  if (token === "" || linkDead) {
    return (
      <AuthSheet eyebrow="Reset password" title="This link doesn't work">
        <p className="text-muted-foreground font-mono text-[12.5px] leading-relaxed tabular-nums">
          It was already used, it expired (reset links last an hour), a newer link replaced it, or
          it was copied incompletely.
        </p>
        <Link href="/forgot-password" className={`${authPrimaryClass} mt-6`}>
          Get a new link
        </Link>
      </AuthSheet>
    );
  }

  return (
    <AuthSheet
      eyebrow="Reset password"
      title="Choose a new password"
      subtitle="Saving it signs you out on every device."
      error={error}
      footer={
        <Link href="/signin" className={authLinkClass}>
          Back to sign in
        </Link>
      }
    >
      <form onSubmit={handleSubmit(onSubmit)} noValidate className="space-y-5">
        <AuthField
          id="password"
          label={`New password · min ${MIN_PASSWORD_LENGTH} chars`}
          error={errors.password?.message}
        >
          <PasswordInput
            id="password"
            autoComplete="new-password"
            disabled={isSubmitting}
            aria-invalid={errors.password ? true : undefined}
            aria-describedby={errors.password ? "password-error" : undefined}
            placeholder="••••••••"
            {...register("password")}
          />
          {strength && <StrengthMeter strength={strength} />}
        </AuthField>
        <AuthField
          id="confirmPassword"
          label="Confirm new password"
          error={errors.confirmPassword?.message}
        >
          <PasswordInput
            id="confirmPassword"
            autoComplete="new-password"
            disabled={isSubmitting}
            aria-invalid={errors.confirmPassword ? true : undefined}
            aria-describedby={errors.confirmPassword ? "confirmPassword-error" : undefined}
            placeholder="••••••••"
            {...register("confirmPassword")}
          />
        </AuthField>
        <button type="submit" disabled={isSubmitting} className={authPrimaryClass}>
          {isSubmitting ? "Saving…" : "Save new password"}
        </button>
      </form>
    </AuthSheet>
  );
}
