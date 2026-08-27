"use client";

import { useState } from "react";
import Link from "next/link";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Check, X, Eye, EyeOff } from "lucide-react";
import { authService } from "@/services/auth";
import { getErrorMessage } from "@/lib/api-errors";
import { Logo } from "@/components/logo";

// Password length bounds, kept in lockstep with the API's DTO policy
// (dto.RegisterRequest: min=12, max=128). Centralized so the validator and the
// strength meter can't drift from the enforced rule — or each other.
const MIN_PASSWORD_LENGTH = 12;
const MAX_PASSWORD_LENGTH = 128;

const registerSchema = z
  .object({
    fullName: z
      .string()
      .min(1, "Full name is required")
      .min(2, "Full name must be at least 2 characters"),
    email: z.string().min(1, "Email is required").email("Invalid email address"),
    password: z
      .string()
      .min(1, "Password is required")
      .min(MIN_PASSWORD_LENGTH, `Password must be at least ${MIN_PASSWORD_LENGTH} characters`)
      .max(MAX_PASSWORD_LENGTH, `Password must be at most ${MAX_PASSWORD_LENGTH} characters`),
    confirmPassword: z.string().min(1, "Please confirm your password"),
    termsAgreed: z.boolean(),
  })
  .refine((data) => data.password === data.confirmPassword, {
    message: "Passwords do not match",
    path: ["confirmPassword"],
  })
  .refine((data) => data.termsAgreed === true, {
    message: "You must agree to the Terms of Service and Privacy Policy",
    path: ["termsAgreed"],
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

  const methods = useForm<RegisterForm>({
    resolver: zodResolver(registerSchema),
    defaultValues: {
      fullName: "",
      email: "",
      password: "",
      confirmPassword: "",
      termsAgreed: false,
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

  // Password strength indicator
  const getPasswordStrength = (pwd: string) => {
    if (!pwd) return null;
    const hasLength = pwd.length >= MIN_PASSWORD_LENGTH;
    const hasLower = /[a-z]/.test(pwd);
    const hasUpper = /[A-Z]/.test(pwd);
    const hasNumber = /[0-9]/.test(pwd);
    const hasSpecial = /[^a-zA-Z0-9]/.test(pwd);

    const strength = [hasLength, hasLower, hasUpper, hasNumber, hasSpecial].filter(Boolean).length;

    if (strength <= 2) return { label: "weak", met: 1 };
    if (strength <= 3) return { label: "fair", met: 2 };
    if (strength <= 4) return { label: "good", met: 3 };
    return { label: "strong", met: 4 };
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
              href="/signin"
              className="env-num bg-env-indigo text-env-cream hover:bg-env-indigo-bright mt-6 inline-flex h-11 items-center justify-center rounded-sm px-6 text-[13px] font-semibold tracking-wide transition-colors"
            >
              Continue to sign in
            </Link>
          </div>
        </div>
      </div>
    );
  }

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
              Tear off a free vault
            </h1>
            <p className="env-num text-env-ink-mid mt-2 text-[12.5px]">
              free plan · no card · two minutes to first secret
            </p>
          </div>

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

            {/* Terms — the whole ruled row is the touch target for the box;
                padding rides the row, so box and text stay on one line */}
            <div className="border-env-cream-line border-t pt-5">
              <div className="flex min-h-11 items-start gap-3 py-1">
                <input
                  type="checkbox"
                  id="terms"
                  disabled={isLoading}
                  aria-invalid={errors.termsAgreed ? true : undefined}
                  aria-describedby={errors.termsAgreed ? "terms-error" : undefined}
                  {...register("termsAgreed")}
                  className="env-num border-env-cream-line accent-env-indigo mt-0.5 size-4 rounded-sm border disabled:cursor-not-allowed disabled:opacity-50"
                />
                <label
                  htmlFor="terms"
                  className="env-num text-env-ink-mid flex-1 text-[12px] leading-relaxed"
                >
                  I agree to the{" "}
                  <Link
                    href="/terms"
                    className="decoration-env-indigo-wash text-env-indigo hover:text-env-ink underline underline-offset-[4px] transition-colors"
                  >
                    Terms of Service
                  </Link>{" "}
                  and{" "}
                  <Link
                    href="/privacy"
                    className="decoration-env-indigo-wash text-env-indigo hover:text-env-ink underline underline-offset-[4px] transition-colors"
                  >
                    Privacy Policy
                  </Link>
                </label>
              </div>
            </div>
            {errors.termsAgreed && (
              <p id="terms-error" className="env-num text-env-red-print mt-1.5 text-[11.5px]">
                {errors.termsAgreed.message}
              </p>
            )}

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

          <div className="env-num text-env-ink-mid border-env-cream-line mt-6 border-t pt-5 text-center text-[12.5px]">
            Already sealed in?{" "}
            <Link
              href="/signin"
              className="decoration-env-indigo-wash text-env-indigo hover:text-env-ink underline underline-offset-[4px] transition-colors"
            >
              Sign in
            </Link>
          </div>
        </div>
      </div>

      <p className="env-label mt-6 text-center">Free plan · no card · 1 vault · 20 secrets</p>
    </div>
  );
}
