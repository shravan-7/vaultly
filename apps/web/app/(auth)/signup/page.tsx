"use client";

import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Check, X, Eye, EyeOff } from "lucide-react";
import { authService } from "@/services/auth";
import { instanceService, signupOpenFor } from "@/services/instance";
import { getErrorMessage } from "@/lib/api-errors";
import {
  MIN_PASSWORD_LENGTH,
  getPasswordStrength,
  newPasswordSchema,
} from "@/lib/auth/password-policy";
import { Logo } from "@/components/logo";
import { ProviderButtons } from "@/components/auth/provider-buttons";
import { safeNextPath, useLocationValue } from "@/lib/use-location";

const registerSchema = z
  .object({
    fullName: z
      .string()
      .min(1, "Full name is required")
      .min(2, "Full name must be at least 2 characters"),
    email: z.string().min(1, "Email is required").email("Invalid email address"),
    password: newPasswordSchema,
    confirmPassword: z.string().min(1, "Please confirm your password"),
  })
  .refine((data) => data.password === data.confirmPassword, {
    message: "Passwords do not match",
    path: ["confirmPassword"],
  });

type RegisterForm = z.infer<typeof registerSchema>;

const inputClass =
  "env-num mt-2 w-full rounded-sm border border-env-cream-line bg-env-cream px-3 py-2.5 text-[13px] text-env-ink transition-colors placeholder:text-env-ink-dim focus:border-env-indigo focus:outline-none disabled:cursor-not-allowed disabled:opacity-50";

export default function SignupPage() {
  const [error, setError] = useState<string | null>(null);
  const [isSuccess, setIsSuccess] = useState(false);
  const [isLoading, setIsLoading] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  // Carried on to sign-in, so an invitee lands back on their invite.
  const next = useLocationValue(safeNextPath);
  const signinHref = next ? `/signin?next=${encodeURIComponent(next)}` : "/signin";

  // Who may sign up here (ADR-056). While it loads, or if it can't be read,
  // the form shows and the API has the last word.
  const instance = useQuery({
    queryKey: ["instance"],
    queryFn: instanceService.get,
    staleTime: 60_000,
  });
  const info = instance.data;

  const methods = useForm<RegisterForm>({
    resolver: zodResolver(registerSchema),
    defaultValues: {
      fullName: "",
      email: "",
      password: "",
      confirmPassword: "",
    },
  });

  const { register, handleSubmit, formState, control } = methods;
  const { errors } = formState;

  const password = useWatch({
    control,
    name: "password",
  });

  const confirmPassword = useWatch({
    control,
    name: "confirmPassword",
  });

  const onSubmit = async (data: RegisterForm) => {
    setError(null);
    setIsLoading(true);

    try {
      await authService.register({
        fullName: data.fullName,
        email: data.email,
        password: data.password,
      });

      // Registration successful — the panel below carries its own exit;
      // no auto-redirect cutting the instructions short
      setIsSuccess(true);
    } catch (err) {
      setError(getErrorMessage(err));
    } finally {
      setIsLoading(false);
    }
  };

  const passwordStrength = getPasswordStrength(password);

  // Success state
  if (isSuccess) {
    return (
      <div>
        <div className="env-cream-field env-shadow-paper env-reveal rounded-sm p-1.5">
          <div
            role="status"
            className="border-env-cream-line rounded-sm border px-6 py-10 text-center sm:px-8"
          >
            <p className="env-stamp mx-auto px-3 py-1.5 text-[11px]">registered</p>
            <h1 className="text-env-ink mt-6 text-2xl font-semibold tracking-[-0.02em]">
              Vault requested
            </h1>
            <p className="env-num text-env-ink-mid mx-auto mt-3 max-w-[38ch] text-[12.5px] leading-relaxed">
              Check your email to verify the address, then sign in. The vault is waiting — nothing
              expires while you do.
            </p>
            <Link
              href={signinHref}
              className="env-num bg-env-indigo text-env-cream hover:bg-env-indigo-bright mt-6 inline-flex h-11 items-center justify-center rounded-sm px-6 text-[13px] font-semibold tracking-wide transition-colors"
            >
              Continue to sign in
            </Link>
          </div>
        </div>
      </div>
    );
  }

  if (!signupOpenFor(info)) {
    return (
      <div>
        <div className="env-cream-field env-shadow-paper env-reveal rounded-sm p-1.5">
          <div className="border-env-cream-line rounded-sm border px-6 py-10 text-center sm:px-8">
            <p className="env-label text-env-ink-mid">Sign up</p>
            <h1 className="text-env-ink mt-3 text-2xl font-semibold tracking-[-0.02em]">
              Sign-up is closed
            </h1>
            <p className="env-num text-env-ink-mid mx-auto mt-3 max-w-[40ch] text-[12.5px] leading-relaxed">
              This Vaultly instance isn&apos;t taking new accounts. Ask whoever runs it to create
              one for you, or to invite you to a workspace.
            </p>
            <Link
              href={signinHref}
              className="env-num bg-env-indigo text-env-cream hover:bg-env-indigo-bright mt-6 inline-flex h-11 items-center justify-center rounded-sm px-6 text-[13px] font-semibold tracking-wide transition-colors"
            >
              Sign in instead
            </Link>
          </div>
        </div>
      </div>
    );
  }

  // What the form should say about this instance's rules, if anything.
  const notice = info?.setupRequired
    ? "This is the first account on this instance: you're setting it up."
    : info?.signupMode === "invite"
      ? "This instance is invite-only: sign up with the address your invitation was sent to."
      : info?.signupDomainsRestricted
        ? "This instance only takes accounts from certain email domains."
        : null;

  return (
    <div>
      {/* The opened sheet */}
      <div className="env-cream-field env-shadow-paper env-reveal rounded-sm p-1.5">
        <div className="border-env-cream-line rounded-sm border px-6 py-8 sm:px-8">
          {/* Brand + header */}
          <div className="mb-8">
            <Link
              href="/"
              className="inline-flex transition-opacity hover:opacity-90"
              aria-label="Vaultly home"
            >
              <Logo size={36} />
            </Link>
            <p className="env-label text-env-ink-mid mt-8">Sign up</p>
            <h1 className="text-env-ink mt-2 text-2xl font-semibold tracking-[-0.02em]">
              Create your account
            </h1>
            <p className="env-num text-env-ink-mid mt-2 text-[12.5px]">
              open source · self-hosted · two minutes to first secret
            </p>
          </div>

          {notice && (
            <p role="note" className="env-num text-env-ink mb-6 text-[12px] leading-relaxed">
              {notice}
            </p>
          )}

          {/* Correction ink — a retryable error is a correction, not a
              record; red print on cream, never the irreversible stamp */}
          {error && (
            <p role="alert" className="env-num text-env-red-print mb-6 text-[12px] leading-relaxed">
              {error}
            </p>
          )}

          {/* Form */}
          <form onSubmit={handleSubmit(onSubmit)} className="space-y-5">
            <div>
              <label htmlFor="fullName">
                <span className="env-num text-env-ink-mid block text-[10px] tracking-[0.18em] uppercase">
                  Full name
                </span>
              </label>
              <input
                id="fullName"
                type="text"
                autoComplete="name"
                disabled={isLoading}
                aria-invalid={errors.fullName ? true : undefined}
                aria-describedby={errors.fullName ? "fullName-error" : undefined}
                {...register("fullName")}
                className={inputClass}
                placeholder="Jane Doe"
              />
              {errors.fullName && (
                <p id="fullName-error" className="env-num text-env-red-print mt-1.5 text-[11.5px]">
                  {errors.fullName.message}
                </p>
              )}
            </div>

            <div>
              <label htmlFor="email">
                <span className="env-num text-env-ink-mid block text-[10px] tracking-[0.18em] uppercase">
                  Email
                </span>
              </label>
              <input
                id="email"
                type="email"
                autoComplete="email"
                disabled={isLoading}
                aria-invalid={errors.email ? true : undefined}
                aria-describedby={errors.email ? "email-error" : undefined}
                {...register("email")}
                className={inputClass}
                placeholder="you@example.com"
              />
              {errors.email && (
                <p id="email-error" className="env-num text-env-red-print mt-1.5 text-[11.5px]">
                  {errors.email.message}
                </p>
              )}
            </div>

            <div>
              <label htmlFor="password">
                <span className="env-num text-env-ink-mid block text-[10px] tracking-[0.18em] uppercase">
                  Password · min {MIN_PASSWORD_LENGTH} chars
                </span>
              </label>
              <div className="relative">
                <input
                  id="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="new-password"
                  disabled={isLoading}
                  aria-invalid={errors.password ? true : undefined}
                  aria-describedby={errors.password ? "password-error" : undefined}
                  {...register("password")}
                  className={`${inputClass} pr-14`}
                  placeholder="••••••••"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  disabled={isLoading}
                  className="text-env-ink-mid hover:text-env-ink absolute top-1/2 right-2 flex size-11 -translate-y-1/2 items-center justify-center transition-colors disabled:cursor-not-allowed disabled:opacity-50"
                  aria-label={showPassword ? "Hide password" : "Show password"}
                >
                  {showPassword ? (
                    <EyeOff className="size-4" strokeWidth={2} />
                  ) : (
                    <Eye className="size-4" strokeWidth={2} />
                  )}
                </button>
              </div>
              {errors.password && (
                <p id="password-error" className="env-num text-env-red-print mt-1.5 text-[11.5px]">
                  {errors.password.message}
                </p>
              )}
              {/* Strength, as filled seal segments */}
              {password && passwordStrength && (
                <div className="env-num text-env-ink-mid mt-2.5 flex items-center gap-2 text-[11px]">
                  <span className="flex gap-1" aria-hidden>
                    {[1, 2, 3, 4].map((seg) => (
                      <span
                        key={seg}
                        className={`h-1.5 w-6 rounded-sm ${
                          seg <= passwordStrength.met ? "bg-env-indigo" : "bg-env-ink-faint"
                        }`}
                      />
                    ))}
                  </span>
                  {passwordStrength.label}
                </div>
              )}
            </div>

            <div>
              <label htmlFor="confirmPassword">
                <span className="env-num text-env-ink-mid block text-[10px] tracking-[0.18em] uppercase">
                  Confirm password
                </span>
              </label>
              <div className="relative">
                <input
                  id="confirmPassword"
                  type={showConfirmPassword ? "text" : "password"}
                  autoComplete="new-password"
                  disabled={isLoading}
                  aria-invalid={errors.confirmPassword ? true : undefined}
                  aria-describedby={errors.confirmPassword ? "confirmPassword-error" : undefined}
                  {...register("confirmPassword")}
                  className={`${inputClass} pr-14`}
                  placeholder="••••••••"
                />
                <button
                  type="button"
                  onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                  disabled={isLoading}
                  className="text-env-ink-mid hover:text-env-ink absolute top-1/2 right-2 flex size-11 -translate-y-1/2 items-center justify-center transition-colors disabled:cursor-not-allowed disabled:opacity-50"
                  aria-label={showConfirmPassword ? "Hide password" : "Show password"}
                >
                  {showConfirmPassword ? (
                    <EyeOff className="size-4" strokeWidth={2} />
                  ) : (
                    <Eye className="size-4" strokeWidth={2} />
                  )}
                </button>
              </div>
              {errors.confirmPassword && (
                <p
                  id="confirmPassword-error"
                  className="env-num text-env-red-print mt-1.5 text-[11.5px]"
                >
                  {errors.confirmPassword.message}
                </p>
              )}
              {/* Match check */}
              {password && confirmPassword && (
                <div className="env-num mt-2.5 flex items-center gap-1.5 text-[11px]">
                  {password === confirmPassword ? (
                    <>
                      <Check className="text-env-indigo size-3.5" strokeWidth={2.5} />
                      <span className="text-env-ink-mid">passwords match</span>
                    </>
                  ) : (
                    <>
                      <X className="text-env-red size-3.5" strokeWidth={2.5} />
                      <span className="text-env-ink-mid">passwords do not match</span>
                    </>
                  )}
                </div>
              )}
            </div>

            <button
              type="submit"
              disabled={isLoading}
              className="env-num bg-env-indigo text-env-cream hover:bg-env-indigo-bright inline-flex h-11 w-full items-center justify-center gap-2 rounded-sm px-6 text-[13px] font-semibold tracking-wide transition-colors disabled:pointer-events-none disabled:opacity-50"
            >
              {isLoading ? (
                <>
                  <svg className="size-4 animate-spin" fill="none" viewBox="0 0 24 24">
                    <circle
                      className="opacity-25"
                      cx="12"
                      cy="12"
                      r="10"
                      stroke="currentColor"
                      strokeWidth="4"
                    />
                    <path
                      className="opacity-75"
                      fill="currentColor"
                      d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
                    />
                  </svg>
                  Sealing...
                </>
              ) : (
                "Create account"
              )}
            </button>
          </form>
          <ProviderButtons next={next} disabled={isLoading} />

          <div className="env-num text-env-ink-mid border-env-cream-line mt-6 border-t pt-5 text-center text-[12.5px]">
            Already sealed in?{" "}
            <Link
              href={signinHref}
              className="decoration-env-indigo-wash text-env-indigo hover:text-env-ink underline underline-offset-[4px] transition-colors"
            >
              Sign in
            </Link>
          </div>
        </div>
      </div>

      <p className="env-label mt-6 text-center">
        Open source · no feature limits · audit log from the first secret
      </p>
    </div>
  );
}
