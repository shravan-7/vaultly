"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Eye, EyeOff } from "lucide-react";
import { useSession } from "@/lib/auth";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { Logo } from "@/components/logo";

const loginSchema = z.object({
  email: z.string().min(1, "Email is required").email("Invalid email address"),
  password: z.string().min(1, "Password is required"),
});

type LoginForm = z.infer<typeof loginSchema>;

export default function LoginPage() {
  const router = useRouter();
  const { login } = useSession();
  const [error, setError] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [showPassword, setShowPassword] = useState(false);

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<LoginForm>({
    resolver: zodResolver(loginSchema),
    defaultValues: {
      email: "",
      password: "",
    },
  });

  const onSubmit = async (data: LoginForm) => {
    setError(null);
    setIsLoading(true);

    try {
      // Establishes the session: calls /auth/login and stores the access token
      // (in memory) and user. The refresh token is set by the backend as an
      // HttpOnly cookie. Throws on failure so we can inspect the error code.
      await login(data);

      router.push("/dashboard");
    } catch (err) {
      const errorCode = getErrorCode(err);
      if (errorCode === "email_not_verified") {
        setError("Please verify your email before signing in.");
      } else if (errorCode === "invalid_credentials") {
        setError("Invalid email or password.");
      } else if (errorCode === "account_locked") {
        setError(
          "Account temporarily locked due to too many failed attempts. Please try again later.",
        );
      } else {
        setError(getErrorMessage(err));
      }
    } finally {
      setIsLoading(false);
    }
  };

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
            <p className="env-label mt-8 text-[rgba(22,24,29,0.55)]">Sign in</p>
            <h1 className="mt-2 text-2xl font-semibold tracking-[-0.02em] text-[var(--env-ink)]">
              Open your vault
            </h1>
            <p className="env-num mt-2 text-[12.5px] text-[rgba(22,24,29,0.62)]">
              every opening is logged · access is revocable
            </p>
          </div>

          {/* Error stamp — irreversible-red, per the world's rule */}
          {error && (
            <div className="env-stamp mb-6 w-full justify-start px-3 py-2.5 text-[11px] tracking-[0.04em] normal-case">
              {error}
            </div>
          )}

          {/* Form */}
          <form onSubmit={handleSubmit(onSubmit)} className="space-y-5">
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
                className="env-num mt-2 w-full rounded-sm border border-[var(--env-cream-line)] bg-[var(--env-cream)] px-3 py-2.5 text-[13px] text-[var(--env-ink)] transition-colors placeholder:text-[rgba(22,24,29,0.4)] focus:border-[var(--env-indigo)] focus:outline-none disabled:cursor-not-allowed disabled:opacity-50"
                placeholder="you@example.com"
              />
              {errors.email && (
                <p className="env-num mt-1.5 text-[11.5px] text-[var(--env-red)]">
                  {errors.email.message}
                </p>
              )}
            </label>

            <div>
              <div className="flex items-baseline justify-between">
                <label htmlFor="password">
                  <span className="env-num block text-[10px] tracking-[0.18em] text-[rgba(22,24,29,0.62)] uppercase">
                    Password
                  </span>
                </label>
                <Link
                  href="/forgot-password"
                  className="env-num text-[11px] text-[var(--env-indigo)] underline decoration-[rgba(44,74,154,0.4)] underline-offset-[4px] transition-colors hover:text-[var(--env-ink)]"
                >
                  Forgot?
                </Link>
              </div>
              <div className="relative mt-2">
                <input
                  id="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="current-password"
                  disabled={isLoading}
                  {...register("password")}
                  className="env-num w-full rounded-sm border border-[var(--env-cream-line)] bg-[var(--env-cream)] px-3 py-2.5 pr-10 text-[13px] text-[var(--env-ink)] transition-colors placeholder:text-[rgba(22,24,29,0.4)] focus:border-[var(--env-indigo)] focus:outline-none disabled:cursor-not-allowed disabled:opacity-50"
                  placeholder="••••••••"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  disabled={isLoading}
                  className="absolute top-1/2 right-3 -translate-y-1/2 text-[rgba(22,24,29,0.55)] transition-colors hover:text-[var(--env-ink)] disabled:cursor-not-allowed disabled:opacity-50"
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
            </div>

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
                  Opening...
                </>
              ) : (
                "Sign in"
              )}
            </button>
          </form>

          <div className="env-num mt-6 border-t border-[var(--env-cream-line)] pt-5 text-center text-[12.5px] text-[rgba(22,24,29,0.62)]">
            No vault yet?{" "}
            <Link
              href="/signup"
              className="text-[var(--env-indigo)] underline decoration-[rgba(44,74,154,0.4)] underline-offset-[4px] transition-colors hover:text-[var(--env-ink)]"
            >
              Start one — free
            </Link>
          </div>
        </div>
      </div>

      <p className="env-label mt-6 text-center">
        Free plan · no card · audit log from the first secret
      </p>
    </div>
  );
}
