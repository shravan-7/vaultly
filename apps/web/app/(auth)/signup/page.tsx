"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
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
  "env-num mt-2 w-full rounded-sm border border-[var(--env-cream-line)] bg-[var(--env-cream)] px-3 py-2.5 text-[13px] text-[var(--env-ink)] transition-colors placeholder:text-[rgba(22,24,29,0.4)] focus:border-[var(--env-indigo)] focus:outline-none disabled:cursor-not-allowed disabled:opacity-50";

export default function SignupPage() {
  const router = useRouter();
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

      // Registration successful
      setIsSuccess(true);

      // Redirect to signin after 2 seconds
      setTimeout(() => {
        router.push("/signin");
      }, 2000);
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
    const hasUpper = /[a-zA-Z]/.test(pwd);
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
        <div className="env-cream-field rounded-sm p-1.5 shadow-[0_24px_60px_-24px_rgba(0,0,0,0.8)]">
          <div className="rounded-sm border border-[var(--env-cream-line)] px-6 py-10 text-center sm:px-8">
            <p className="env-stamp mx-auto px-3 py-1.5 text-[11px]">registered</p>
            <h1 className="mt-6 text-2xl font-semibold tracking-[-0.02em] text-[var(--env-ink)]">
              Vault requested
            </h1>
            <p className="env-num mt-3 text-[12.5px] leading-relaxed text-[rgba(22,24,29,0.62)]">
              Check your email to verify the address, then sign in. Redirecting you now...
            </p>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div>
      {/* The opened sheet */}
      <div className="env-cream-field rounded-sm p-1.5 shadow-[0_24px_60px_-24px_rgba(0,0,0,0.8)]">
        <div className="rounded-sm border border-[var(--env-cream-line)] px-6 py-8 sm:px-8">
          {/* Brand + header */}
          <div className="mb-8">
            <Link
              href="/"
              className="inline-flex transition-opacity hover:opacity-90"
              aria-label="Vaultly home"
            >
              <Logo size={36} />
            </Link>
            <p className="env-label mt-8 text-[rgba(22,24,29,0.55)]">Sign up</p>
            <h1 className="mt-2 text-2xl font-semibold tracking-[-0.02em] text-[var(--env-ink)]">
              Tear off a free vault
            </h1>
            <p className="env-num mt-2 text-[12.5px] text-[rgba(22,24,29,0.62)]">
              free plan · no card · two minutes to first secret
            </p>
          </div>

          {/* Error stamp */}
          {error && (
            <div className="env-stamp mb-6 w-full justify-start px-3 py-2.5 text-[11px] tracking-[0.04em] normal-case">
              {error}
            </div>
          )}

          {/* Form */}
          <form onSubmit={handleSubmit(onSubmit)} className="space-y-5">
            <label htmlFor="fullName" className="block">
              <span className="env-num block text-[10px] tracking-[0.18em] text-[rgba(22,24,29,0.62)] uppercase">
                Full name
              </span>
              <input
                id="fullName"
                type="text"
                autoComplete="name"
                disabled={isLoading}
                {...register("fullName")}
                className={inputClass}
                placeholder="Jane Doe"
              />
              {errors.fullName && (
                <p className="env-num mt-1.5 text-[11.5px] text-[var(--env-red)]">
                  {errors.fullName.message}
                </p>
              )}
            </label>

            <label htmlFor="email" className="block">
              <span className="env-num block text-[10px] tracking-[0.18em] text-[rgba(22,24,29,0.62)] uppercase">
                Email
              </span>
              <input
                id="email"
                type="email"
                autoComplete="email"
                disabled={isLoading}
                {...register("email")}
                className={inputClass}
                placeholder="you@example.com"
              />
              {errors.email && (
                <p className="env-num mt-1.5 text-[11.5px] text-[var(--env-red)]">
                  {errors.email.message}
                </p>
              )}
            </label>

            <div>
              <label htmlFor="password">
                <span className="env-num block text-[10px] tracking-[0.18em] text-[rgba(22,24,29,0.62)] uppercase">
                  Password · min {MIN_PASSWORD_LENGTH} chars
                </span>
              </label>
              <div className="relative">
                <input
                  id="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="new-password"
                  disabled={isLoading}
                  {...register("password")}
                  className={`${inputClass} pr-10`}
                  placeholder="••••••••"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  disabled={isLoading}
                  className="absolute top-1/2 right-3 mt-2 -translate-y-1/2 text-[rgba(22,24,29,0.55)] transition-colors hover:text-[var(--env-ink)] disabled:cursor-not-allowed disabled:opacity-50"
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
                <p className="env-num mt-1.5 text-[11.5px] text-[var(--env-red)]">
                  {errors.password.message}
                </p>
              )}
              {/* Strength, as filled seal segments */}
              {password && passwordStrength && (
                <div className="env-num mt-2.5 flex items-center gap-2 text-[11px] text-[rgba(22,24,29,0.62)]">
                  <span className="flex gap-1" aria-hidden>
                    {[1, 2, 3, 4].map((seg) => (
                      <span
                        key={seg}
                        className={`h-1.5 w-6 rounded-sm ${
                          seg <= passwordStrength.met
                            ? "bg-[var(--env-indigo)]"
                            : "bg-[rgba(22,24,29,0.15)]"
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
                <span className="env-num block text-[10px] tracking-[0.18em] text-[rgba(22,24,29,0.62)] uppercase">
                  Confirm password
                </span>
              </label>
              <div className="relative">
                <input
                  id="confirmPassword"
                  type={showConfirmPassword ? "text" : "password"}
                  autoComplete="new-password"
                  disabled={isLoading}
                  {...register("confirmPassword")}
                  className={`${inputClass} pr-10`}
                  placeholder="••••••••"
                />
                <button
                  type="button"
                  onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                  disabled={isLoading}
                  className="absolute top-1/2 right-3 mt-2 -translate-y-1/2 text-[rgba(22,24,29,0.55)] transition-colors hover:text-[var(--env-ink)] disabled:cursor-not-allowed disabled:opacity-50"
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
                <p className="env-num mt-1.5 text-[11.5px] text-[var(--env-red)]">
                  {errors.confirmPassword.message}
                </p>
              )}
              {/* Match check */}
              {password && confirmPassword && (
                <div className="env-num mt-2.5 flex items-center gap-1.5 text-[11px]">
                  {password === confirmPassword ? (
                    <>
                      <Check className="size-3.5 text-[var(--env-indigo)]" strokeWidth={2.5} />
                      <span className="text-[rgba(22,24,29,0.62)]">passwords match</span>
                    </>
                  ) : (
                    <>
                      <X className="size-3.5 text-[var(--env-red)]" strokeWidth={2.5} />
                      <span className="text-[rgba(22,24,29,0.62)]">passwords do not match</span>
                    </>
                  )}
                </div>
              )}
            </div>

            {/* Terms */}
            <div className="flex items-start gap-3 border-t border-[var(--env-cream-line)] pt-5">
              <input
                type="checkbox"
                id="terms"
                disabled={isLoading}
                {...register("termsAgreed")}
                className="env-num mt-0.5 size-4 rounded-sm border border-[var(--env-cream-line)] accent-[var(--env-indigo)] disabled:cursor-not-allowed disabled:opacity-50"
              />
              <label
                htmlFor="terms"
                className="env-num text-[12px] leading-relaxed text-[rgba(22,24,29,0.72)]"
              >
                I agree to the{" "}
                <Link
                  href="/terms"
                  className="text-[var(--env-indigo)] underline decoration-[rgba(44,74,154,0.4)] underline-offset-[4px] transition-colors hover:text-[var(--env-ink)]"
                >
                  Terms of Service
                </Link>{" "}
                and{" "}
                <Link
                  href="/privacy"
                  className="text-[var(--env-indigo)] underline decoration-[rgba(44,74,154,0.4)] underline-offset-[4px] transition-colors hover:text-[var(--env-ink)]"
                >
                  Privacy Policy
                </Link>
              </label>
            </div>
            {errors.termsAgreed && (
              <p className="env-num -mt-2 text-[11.5px] text-[var(--env-red)]">
                {errors.termsAgreed.message}
              </p>
            )}

            <button
              type="submit"
              disabled={isLoading}
              className="env-num inline-flex h-11 w-full items-center justify-center gap-2 rounded-sm bg-[var(--env-indigo)] px-6 text-[13px] font-semibold tracking-wide text-[var(--env-cream)] transition-colors hover:bg-[var(--env-indigo-bright)] disabled:pointer-events-none disabled:opacity-50"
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

          <div className="env-num mt-6 border-t border-[var(--env-cream-line)] pt-5 text-center text-[12.5px] text-[rgba(22,24,29,0.62)]">
            Already sealed in?{" "}
            <Link
              href="/signin"
              className="text-[var(--env-indigo)] underline decoration-[rgba(44,74,154,0.4)] underline-offset-[4px] transition-colors hover:text-[var(--env-ink)]"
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
