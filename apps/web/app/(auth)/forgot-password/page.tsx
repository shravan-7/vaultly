"use client";

import { useState } from "react";
import Link from "next/link";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import {
  AuthField,
  AuthSheet,
  authInputClass,
  authLinkClass,
  authPrimaryClass,
} from "@/components/auth/auth-sheet";
import { getErrorMessage } from "@/lib/api-errors";
import { authService } from "@/services/auth";

const schema = z.object({
  email: z.string().min(1, "Email is required").email("Invalid email address"),
});

type ForgotForm = z.infer<typeof schema>;

/**
 * Forgot Password - ask for a reset link (Slice 2.2)
 *
 * The confirmation is the same whether or not the address has an account,
 * because the API's answer is: this page must never tell anyone which
 * addresses are registered.
 */
export default function ForgotPasswordPage() {
  const [sentTo, setSentTo] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<ForgotForm>({ resolver: zodResolver(schema), defaultValues: { email: "" } });

  const onSubmit = async ({ email }: ForgotForm) => {
    setError(null);
    try {
      await authService.requestPasswordReset(email);
      setSentTo(email);
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  const backToSignIn = (
    <>
      Remembered it?{" "}
      <Link href="/signin" className={authLinkClass}>
        Sign in
      </Link>
    </>
  );

  if (sentTo) {
    return (
      <AuthSheet eyebrow="Reset password" title="Check your email" footer={backToSignIn}>
        <p
          role="status"
          className="text-muted-foreground font-mono text-[12.5px] leading-relaxed tabular-nums"
        >
          If an account uses <span className="text-foreground">{sentTo}</span>, we sent it a link to
          choose a new password. The link works once and expires in an hour. Nothing arrived? Check
          spam, or ask again in a minute.
        </p>
      </AuthSheet>
    );
  }

  return (
    <AuthSheet
      eyebrow="Reset password"
      title="Forgot your password?"
      subtitle="Enter your account's email and we'll send you a link to choose a new one."
      error={error}
      footer={backToSignIn}
    >
      <form onSubmit={handleSubmit(onSubmit)} noValidate className="space-y-5">
        <AuthField id="email" label="Email" error={errors.email?.message}>
          <input
            id="email"
            type="email"
            autoComplete="email"
            disabled={isSubmitting}
            aria-invalid={errors.email ? true : undefined}
            aria-describedby={errors.email ? "email-error" : undefined}
            {...register("email")}
            className={authInputClass}
            placeholder="you@example.com"
          />
        </AuthField>
        <button type="submit" disabled={isSubmitting} className={authPrimaryClass}>
          {isSubmitting ? "Sending…" : "Send reset link"}
        </button>
      </form>
    </AuthSheet>
  );
}
