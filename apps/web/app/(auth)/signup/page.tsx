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
      .min(
        MIN_PASSWORD_LENGTH,
        `Password must be at least ${MIN_PASSWORD_LENGTH} characters`,
      )
      .max(
        MAX_PASSWORD_LENGTH,
        `Password must be at most ${MAX_PASSWORD_LENGTH} characters`,
      ),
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
    const hasUpper = /[A-Z]/.test(pwd);
    const hasNumber = /[0-9]/.test(pwd);
    const hasSpecial = /[^a-zA-Z0-9]/.test(pwd);

    const strength = [hasLength, hasLower, hasUpper, hasNumber, hasSpecial].filter(Boolean).length;

    if (strength <= 2) return { label: "Weak", color: "text-error" };
    if (strength <= 3) return { label: "Fair", color: "text-warning" };
    if (strength <= 4) return { label: "Good", color: "text-info" };
    return { label: "Strong", color: "text-success" };
  };

  const passwordStrength = getPasswordStrength(password);

  // Success state
  if (isSuccess) {
    return (
      <>
        <div className="bg-card border-border rounded-2xl border p-8 text-center shadow-lg">
          <div className="bg-success/10 text-success mx-auto mb-4 flex size-14 items-center justify-center rounded-full">
            <Check className="size-7" strokeWidth={2.5} />
          </div>
          <h2 className="text-2xl font-semibold tracking-tight">Account created</h2>
          <p className="text-muted-foreground mt-2 text-base">Redirecting you to signin...</p>
        </div>
      </>
    );
  }

  return (
    <>
      {/* Logo/Brand */}
      <div className="mb-8 flex items-center justify-center gap-3">
        <Link href="/" className="transition-opacity hover:opacity-90">
          <Logo size={44} />
        </Link>
      </div>

      {/* Header */}
      <div className="mb-8 text-center">
        <h1 className="text-3xl font-semibold tracking-tight sm:text-4xl">Sign up</h1>
        <p className="text-muted-foreground mt-2 text-base">
          Create your workspace to start securing secrets
        </p>
      </div>

      {/* Error alert */}
      {error && (
        <div className="bg-error/10 border-error/30 text-error mb-6 flex items-start gap-3 rounded-lg border p-4">
          <svg className="size-5 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <circle
              cx="12"
              cy="12"
              r="10"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
            <path
              d="M12 8v4m0 4h.01"
              strokeWidth="2.5"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
          <p className="text-sm leading-relaxed">{error}</p>
        </div>
      )}

      {/* Form */}
      <form onSubmit={handleSubmit(onSubmit)} className="space-y-5">
        {/* Full name field */}
        <div className="space-y-2">
          <label htmlFor="fullName" className="text-muted-foreground block text-sm font-medium">
            Full name
          </label>
          <input
            id="fullName"
            type="text"
            autoComplete="name"
            disabled={isLoading}
            {...register("fullName")}
            className="border-input bg-card text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background placeholder:text-muted-foreground/60 w-full rounded-lg border px-4 py-2.5 text-sm transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
            placeholder="Jane Doe"
          />
          {errors.fullName && <p className="text-error text-sm">{errors.fullName.message}</p>}
        </div>

        {/* Email field */}
        <div className="space-y-2">
          <label htmlFor="email" className="text-muted-foreground block text-sm font-medium">
            Email
          </label>
          <input
            id="email"
            type="email"
            autoComplete="email"
            disabled={isLoading}
            {...register("email")}
            className="border-input bg-card text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background placeholder:text-muted-foreground/60 w-full rounded-lg border px-4 py-2.5 text-sm transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
            placeholder="you@example.com"
          />
          {errors.email && <p className="text-error text-sm">{errors.email.message}</p>}
        </div>

        {/* Password field */}
        <div className="space-y-2">
          <label htmlFor="password" className="text-muted-foreground block text-sm font-medium">
            Password
          </label>
          <div className="relative">
            <input
              id="password"
              type={showPassword ? "text" : "password"}
              autoComplete="new-password"
              disabled={isLoading}
              {...register("password")}
              className="border-input bg-card text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background placeholder:text-muted-foreground/60 w-full rounded-lg border px-4 py-2.5 pr-10 text-sm transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
              placeholder="••••••••"
            />
            <button
              type="button"
              onClick={() => setShowPassword(!showPassword)}
              disabled={isLoading}
              className="text-muted-foreground hover:text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background absolute top-1/2 right-3 -translate-y-1/2 transition-colors focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
              aria-label={showPassword ? "Hide password" : "Show password"}
            >
              {showPassword ? (
                <EyeOff className="size-4" strokeWidth={2} />
              ) : (
                <Eye className="size-4" strokeWidth={2} />
              )}
            </button>
          </div>
          {errors.password && <p className="text-error text-sm">{errors.password.message}</p>}
          {/* Password strength indicator */}
          {password && passwordStrength && (
            <div className="flex items-center gap-2 text-sm">
              <div className="bg-muted h-1.5 flex-1 overflow-hidden rounded-full">
                <div
                  className={`h-full transition-all ${
                    passwordStrength.label === "Weak"
                      ? "bg-error w-1/4"
                      : passwordStrength.label === "Fair"
                        ? "bg-warning w-2/4"
                        : passwordStrength.label === "Good"
                          ? "bg-info w-3/4"
                          : "bg-success w-full"
                  }`}
                />
              </div>
              <span className={passwordStrength.color}>{passwordStrength.label}</span>
            </div>
          )}
        </div>

        {/* Confirm password field */}
        <div className="space-y-2">
          <label
            htmlFor="confirmPassword"
            className="text-muted-foreground block text-sm font-medium"
          >
            Confirm password
          </label>
          <div className="relative">
            <input
              id="confirmPassword"
              type={showConfirmPassword ? "text" : "password"}
              autoComplete="new-password"
              disabled={isLoading}
              {...register("confirmPassword")}
              className="border-input bg-card text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background placeholder:text-muted-foreground/60 w-full rounded-lg border px-4 py-2.5 pr-10 text-sm transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
              placeholder="••••••••"
            />
            <button
              type="button"
              onClick={() => setShowConfirmPassword(!showConfirmPassword)}
              disabled={isLoading}
              className="text-muted-foreground hover:text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background absolute top-1/2 right-3 -translate-y-1/2 transition-colors focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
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
            <p className="text-error text-sm">{errors.confirmPassword.message}</p>
          )}
          {/* Password match indicator */}
          {password && confirmPassword && (
            <div className="flex items-center gap-1.5 text-sm">
              {password === confirmPassword ? (
                <>
                  <Check className="text-success size-4" strokeWidth={2.5} />
                  <span className="text-success">Passwords match</span>
                </>
              ) : (
                <>
                  <X className="text-error size-4" strokeWidth={2.5} />
                  <span className="text-error">Passwords do not match</span>
                </>
              )}
            </div>
          )}
        </div>

        {/* Terms agreement */}
        <div className="flex items-start gap-3">
          <input
            type="checkbox"
            id="terms"
            disabled={isLoading}
            {...register("termsAgreed")}
            className="border-input bg-card focus-visible:ring-accent/50 focus-visible:ring-offset-background mt-0.5 size-4 rounded border transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
          />
          <label htmlFor="terms" className="text-muted-foreground text-sm leading-relaxed">
            I agree to the{" "}
            <Link
              href="/terms"
              className="text-accent hover:text-accent-hover font-medium transition-colors"
            >
              Terms of Service
            </Link>{" "}
            and{" "}
            <Link
              href="/privacy"
              className="text-accent hover:text-accent-hover font-medium transition-colors"
            >
              Privacy Policy
            </Link>
          </label>
        </div>
        {errors.termsAgreed && <p className="text-error text-sm">{errors.termsAgreed.message}</p>}

        {/* Submit button */}
        <button
          type="submit"
          disabled={isLoading}
          className="group bg-accent text-accent-foreground hover:bg-accent-hover hover:shadow-accent/25 active:bg-accent-active focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg px-6 text-sm font-medium transition-all hover:-translate-y-px hover:shadow-lg focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0 disabled:pointer-events-none disabled:opacity-50"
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
              Creating account...
            </>
          ) : (
            "Create account"
          )}
        </button>
      </form>

      {/* Sign in link */}
      <div className="mt-8 text-center text-sm">
        <span className="text-muted-foreground">Already have an account?</span>{" "}
        <Link
          href="/signin"
          className="text-accent hover:text-accent-hover font-medium transition-colors"
        >
          Sign in
        </Link>
      </div>

      {/* Trust indicator */}
      <p className="text-muted-foreground mt-8 text-center text-xs">No credit card required.</p>
    </>
  );
}
